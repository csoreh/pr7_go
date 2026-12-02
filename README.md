# Практична робота 7. gRPC-сервіс обробки медіафайлів

## Мета

Розробити gRPC-сервіс мовою Go на основі proto3-контракту. Навчитися описувати RPC-методи, генерувати Go-код, додавати валідацію, інтерцептор логування та reflection для тестування через grpcurl.

## Завдання

1. Описати контракт сервісу в файлі media.proto.
2. Згенерувати Go-код для повідомлень і gRPC-клієнта та сервера.
3. Реалізувати методи SubmitJob і GetJobStatus.
4. Додати перевірку вхідних даних, логування викликів і reflection.
5. Перевірити роботу сервера через grpcurl.

## Опис програми

Проєкт має модуль media-service і використовує Go 1.27.1, gRPC v1.85.0, protobuf v1.36.12 і github.com/google/uuid v1.6.0. Контракт описано в proto/media.proto, згенеровані файли media.pb.go і media_grpc.pb.go лежать у папці proto. Для генерації використовується buf з конфігурацією buf.yaml і buf.gen.yaml.

### Контракт

У пакеті media описано enum MediaFormat зі значеннями MEDIA_FORMAT_UNSPECIFIED, MEDIA_FORMAT_PNG, MEDIA_FORMAT_JPEG, MEDIA_FORMAT_WEBP і MEDIA_FORMAT_MP4.

Сервіс MediaService містить два унарні методи:

- SubmitJob приймає ProcessMediaRequest і повертає JobResponse.
- GetJobStatus приймає GetJobStatusRequest і повертає JobStatusResponse.

ProcessMediaRequest містить client_id, filename, target_format і quality_level. JobResponse містить job_id, status і created_at у Unix-секундах. GetJobStatusRequest містить job_id. JobStatusResponse містить job_id, status, progress_percent і completed_at, де completed_at дорівнює 0, поки завдання не завершене.

### Сервер

У cmd/server/main.go реалізовано такі частини:

- job зберігає запит і час створення. Метод progress обчислює стан залежно від часу: перші 2 секунди статус QUEUED з прогресом 0, до 20 секунд статус PROCESSING з відсотком виконання, після 20 секунд статус COMPLETED з прогресом 100 і часом завершення.
- mediaServer містить мапу jobs і sync.RWMutex для безпечного доступу з різних горутин.
- validate перевіряє, що client_id і filename не порожні, target_format вказано, а quality_level знаходиться в межах від 1 до 100. У разі помилки повертається статус InvalidArgument.
- SubmitJob перевіряє запит, генерує UUID, зберігає завдання, пише інформацію в лог і повертає JobResponse зі статусом QUEUED.
- GetJobStatus шукає завдання за job_id. Якщо завдання немає, повертається код NotFound з повідомленням job not found. Інакше обчислюється поточний прогрес.
- logCalls є унарним інтерцептором, який логує повний метод, код завершення і тривалість виклику.

Сервер слухає порт 50051, реєструє MediaService і вмикає reflection, тому grpcurl може отримати список сервісів і методи без окремого proto-файлу.

## Запуск

```
cd pr7_go
go run ./cmd/server
```

Перевірка списку сервісів:

```
grpcurl -plaintext localhost:50051 list
```

Створення завдання:

```
grpcurl -plaintext -d "{\"client_id\":\"c1\",\"filename\":\"a.png\",\"target_format\":\"MEDIA_FORMAT_WEBP\",\"quality_level\":80}" localhost:50051 media.MediaService/SubmitJob
```

Отримання статусу завдання:

```
grpcurl -plaintext -d "{\"job_id\":\"<id>\"}" localhost:50051 media.MediaService/GetJobStatus
```

Перегенерація Go-коду з proto-файлу:

```
buf generate
```

## Результати виконання

Скріншот 1. Запуск gRPC-сервера, створення завдання та журнал викликів.

![Журнал gRPC-сервера](screenshots/01_server.png)

Скріншот 2. Виклики через grpcurl: список сервісів, SubmitJob і GetJobStatus.

![Виклики grpcurl](screenshots/02_grpcurl.png)

На першому скріншоті видно, що сервер слухає :50051, прийняв нове завдання 20699f4b-f971-4182-a9ed-882209cfbaad для файлу a.png з якістю 80 від клієнта c1. Виклик SubmitJob завершився з кодом OK за 75.882 мкс, а виклик GetJobStatus - з кодом NotFound за 7.646 мкс.

На другому скріншоті grpcurl показує доступні сервіси reflection і media.MediaService. SubmitJob повернув jobId 20699f4b-f971-4182-a9ed-882209cfbaad, статус QUEUED і createdAt 1796235119. Виклик GetJobStatus у наведеному запуску повернув помилку NotFound з повідомленням job not found, що демонструє обробку невідомого ідентифікатора. Щоб отримати статус створеного завдання, у запиті потрібно передати саме той job_id, який повернув SubmitJob.

## Висновки

У роботі реалізовано gRPC-сервіс з контрактом на основі proto3. Генерація коду дозволила отримати типізовані повідомлення та клієнтські й серверні заглушки без ручного написання серіалізації.

Унарні методи SubmitJob і GetJobStatus показали основний сценарій роботи сервісу: створення завдання, збереження його в пам'яті та обчислення прогресу за часом. Валідація повертає зрозумілі коди InvalidArgument, а для невідомого завдання використовується NotFound. Інтерцептор спрощує діагностику, а reflection дозволяє тестувати сервіс через grpcurl без додаткових файлів. Дані зберігаються лише в пам'яті, тому після перезапуску сервера завдання втрачаються.
