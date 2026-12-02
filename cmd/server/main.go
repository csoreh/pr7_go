package main

import (
	"context"
	"log"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"

	mediav1 "media-service/proto"
)

const processingTime = 20 * time.Second

type job struct {
	req       *mediav1.ProcessMediaRequest
	createdAt time.Time
}

func (j job) progress(now time.Time) (string, int32, int64) {
	elapsed := now.Sub(j.createdAt)
	switch {
	case elapsed < 2*time.Second:
		return "QUEUED", 0, 0
	case elapsed < processingTime:
		pct := int32(elapsed * 100 / processingTime)
		return "PROCESSING", pct, 0
	default:
		return "COMPLETED", 100, j.createdAt.Add(processingTime).Unix()
	}
}

type mediaServer struct {
	mediav1.UnimplementedMediaServiceServer

	mu   sync.RWMutex
	jobs map[string]job
}

func newMediaServer() *mediaServer {
	return &mediaServer{jobs: make(map[string]job)}
}

func validate(r *mediav1.ProcessMediaRequest) error {
	if strings.TrimSpace(r.GetClientId()) == "" {
		return status.Error(codes.InvalidArgument, "client_id is required")
	}
	if strings.TrimSpace(r.GetFilename()) == "" {
		return status.Error(codes.InvalidArgument, "filename is required")
	}
	if r.GetTargetFormat() == mediav1.MediaFormat_MEDIA_FORMAT_UNSPECIFIED {
		return status.Error(codes.InvalidArgument, "target_format must be set")
	}
	if q := r.GetQualityLevel(); q < 1 || q > 100 {
		return status.Errorf(codes.InvalidArgument, "quality_level must be in 1..100, got %d", q)
	}
	return nil
}

func (s *mediaServer) SubmitJob(_ context.Context, req *mediav1.ProcessMediaRequest) (*mediav1.JobResponse, error) {
	if err := validate(req); err != nil {
		return nil, err
	}

	id := uuid.NewString()
	now := time.Now()

	s.mu.Lock()
	s.jobs[id] = job{req: req, createdAt: now}
	s.mu.Unlock()

	log.Printf("нове завдання %s: %s -> %s (q=%d) від %s",
		id, req.GetFilename(), req.GetTargetFormat(), req.GetQualityLevel(), req.GetClientId())

	return &mediav1.JobResponse{JobId: id, Status: "QUEUED", CreatedAt: now.Unix()}, nil
}

func (s *mediaServer) GetJobStatus(_ context.Context, req *mediav1.GetJobStatusRequest) (*mediav1.JobStatusResponse, error) {
	s.mu.RLock()
	j, ok := s.jobs[req.GetJobId()]
	s.mu.RUnlock()

	if !ok {
		return nil, status.Errorf(codes.NotFound, "job %q not found", req.GetJobId())
	}

	st, pct, done := j.progress(time.Now())
	return &mediav1.JobStatusResponse{
		JobId:           req.GetJobId(),
		Status:          st,
		ProgressPercent: pct,
		CompletedAt:     done,
	}, nil
}

func logCalls(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
	start := time.Now()
	resp, err := next(ctx, req)
	log.Printf("%s -> %s (%v)", info.FullMethod, status.Code(err), time.Since(start))
	return resp, err
}

func main() {
	lis, err := net.Listen("tcp", ":50051")
	if err != nil {
		log.Fatalf("listen: %v", err)
	}

	srv := grpc.NewServer(grpc.UnaryInterceptor(logCalls))
	mediav1.RegisterMediaServiceServer(srv, newMediaServer())
	reflection.Register(srv)

	log.Println("gRPC MediaService слухає :50051")
	if err := srv.Serve(lis); err != nil {
		log.Fatal(err)
	}
}
