.PHONY: build test demo real-test clean
build:
	mkdir -p bin
	go build -mod=readonly -o bin/smgctl ./cmd/smgctl
test: build
	go test -race ./...
	go vet ./...
	python3 test/smoke.py --binary ./bin/smgctl
	python3 test/fleet.py --binary ./bin/smgctl
demo: build
	python3 test/demo.py --binary ./bin/smgctl
real-test: build
	bash test/real.sh ./bin/smgctl
clean:
	rm -f bin/smgctl
