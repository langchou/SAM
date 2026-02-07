.PHONY: build run test lint vet migrate-up migrate-down docker-up docker-down clean

# Build the SAM binary
build:
	go build -o bin/sam ./cmd/sam

# Run the SAM server
run: build
	./bin/sam

# Run all tests
test:
	go test -v -race -count=1 ./...

# Run tests with coverage
test-coverage:
	go test -v -race -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

# Run go vet
vet:
	go vet ./...

# Run golangci-lint
lint: vet
	@if command -v golangci-lint > /dev/null 2>&1; then \
		golangci-lint run ./...; \
	else \
		echo "golangci-lint not installed, running go vet only"; \
	fi

# Run database migrations up
migrate-up:
	@if command -v migrate > /dev/null 2>&1; then \
		migrate -path migrations -database "$${DATABASE_URL:-postgres://sam:password@localhost:5432/sam?sslmode=disable}" up; \
	else \
		echo "golang-migrate CLI not installed. Install with: go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest"; \
	fi

# Run database migrations down
migrate-down:
	@if command -v migrate > /dev/null 2>&1; then \
		migrate -path migrations -database "$${DATABASE_URL:-postgres://sam:password@localhost:5432/sam?sslmode=disable}" down; \
	else \
		echo "golang-migrate CLI not installed. Install with: go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest"; \
	fi

# Start Docker Compose services
docker-up:
	docker compose -f ../docker-compose.yml up -d

# Stop Docker Compose services
docker-down:
	docker compose -f ../docker-compose.yml down

# Clean build artifacts
clean:
	rm -rf bin/ coverage.out coverage.html
