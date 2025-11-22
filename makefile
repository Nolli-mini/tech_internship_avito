.PHONY: generate generate-models generate-server generate-client generate-all docker-up docker-down integration-test integration-test-local

ifeq ($(OS),Windows_NT)
    # Windows commands
    MKDIR = if not exist $(1) mkdir $(1)
    RM = if exist $(1) rmdir /s /q $(1)
    PATH_SEP = \\
    MKDIR_P = if not exist $(1) mkdir $(1)
    SET_ENV = set
    ENV_SEP = &
else
    # Linux/Mac commands
    MKDIR = mkdir -p $(1)
    RM = rm -rf $(1)
    PATH_SEP = /
    MKDIR_P = mkdir -p $(1)
    SET_ENV =
    ENV_SEP = ;
endif

# Функция для создания пути с правильным разделителем
path = $(subst /,$(PATH_SEP),$(1))

generate: generate-models generate-server

generate-models:
	$(call MKDIR_P,internal$(PATH_SEP)api)
	oapi-codegen -package api -generate types openapi.yml > $(call path,internal/api/models.gen.go)

generate-server:
	$(call MKDIR_P,internal$(PATH_SEP)api)
	oapi-codegen -package api -generate gin-server openapi.yml > $(call path,internal/api/server.gen.go)

generate-client:
	$(call MKDIR_P,internal$(PATH_SEP)api)
	oapi-codegen -package api -generate client openapi.yml > $(call path,internal/api/client.gen.go)

generate-all: generate-models generate-server generate-client 

build: generate
	go build -o $(call path,bin/server) $(call path,cmd/server/main.go)

run: build
	$(call path,bin/server)

clean:
	$(call RM,bin)
	$(call RM,internal$(PATH_SEP)api)

test:
	go test ./...

integration-test:
	docker-compose --profile test up --build --abort-on-container-exit --exit-code-from integration-tests

integration-test-local:
	go test -v ./tests/integration

docker-up:
	docker-compose up --build

docker-down:
	docker-compose down