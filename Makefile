.PHONY: test vet

test:
	go test -race -count=1 ./...

vet:
	go vet ./...
	@out="$$(gofmt -s -l .)"; if [ -n "$$out" ]; then echo "gofmt -s needs to run on:"; echo "$$out"; exit 1; fi
