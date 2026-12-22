.PHONY: up down generate check api-check web-check e2e

up:            ## Run everything locally
	docker compose up --build

down:
	docker compose down

generate:      ## Regenerate all code derived from openapi.yaml and the SQL
	cd api && go tool oapi-codegen -config oapi-codegen.yaml openapi.yaml && go tool sqlc generate
	cd web && npm run gen:api

check: api-check web-check

api-check:
	cd api && go vet ./... && go tool staticcheck ./... && golangci-lint run ./... && go test -race -count=1 ./...

web-check:
	cd web && npm run lint && npm run typecheck && npm test && npm run build

e2e:           ## Needs the back end running (make up, or: docker compose up -d api worker)
	cd web && npm run build && npm run e2e
