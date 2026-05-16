.PHONY: build backend plugin clean dev

ifeq ($(OS),Windows_NT)
    EXT := .exe
else
    EXT :=
endif

build: backend plugin

backend:
	cd backend && go build -ldflags="-s -w" -o ../bin/memory-server$(EXT) .

plugin:
	cd plugin && npx tsc

clean:
	rm -rf bin/ plugin/dist/

dev:
	cd backend && go run . --port 3847 &
	cd plugin && npx tsc --watch
