.PHONY: setup build web run demo dev-api dev-web test

setup:
	go mod download
	pnpm --dir web install --frozen-lockfile

web:
	pnpm --dir web run build

build: web
	go build -o bin/laundry ./cmd/laundry

run: build
	./bin/laundry

demo: build
	./bin/laundry -schools configs/demo -db :memory: -demo-history

dev-api:
	go run ./cmd/laundry -web ''

dev-web:
	pnpm --dir web run dev

test: web
	go vet ./...
	go test -race ./...
	pnpm --dir web test
