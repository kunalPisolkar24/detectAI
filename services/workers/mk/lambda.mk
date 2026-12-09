LAMBDA_ARCH ?= arm64
LAMBDA_BINARY := bootstrap
LAMBDA_ZIP := function.zip

.PHONY: build-lambda clean-lambda help-lambda

help-lambda:
	@echo "Lambda commands (mk/lambda.mk):"
	@echo "  build-lambda  cross-compile cmd/lambda and zip it for a provided.al2023 runtime"
	@echo "  clean-lambda  remove the generated bootstrap and zip"
	@echo ""

build-lambda:
	CGO_ENABLED=0 GOOS=linux GOARCH=$(LAMBDA_ARCH) \
		go build -trimpath -buildvcs=false -ldflags="-s -w" -o $(LAMBDA_BINARY) ./cmd/lambda
	zip -j $(LAMBDA_ZIP) $(LAMBDA_BINARY)

clean-lambda:
	rm -f $(LAMBDA_BINARY) $(LAMBDA_ZIP)
