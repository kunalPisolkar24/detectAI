# Contract codegen. The proto in proto/ is the source of truth; the Python
# stubs beside it are derived and stay out of git.

.PHONY: proto help-proto

help-proto:
	@echo "  Codegen (mk/proto.mk):"
	@echo "    proto            generate Python gRPC stubs and type stubs into proto/inference/"
	@echo ""

proto:
	poetry run python -m grpc_tools.protoc \
		-Iproto \
		--python_out=proto \
		--pyi_out=proto \
		--grpc_python_out=proto \
		proto/inference/inference_service.proto \
		proto/inference/detection.proto
	sed -i 's/^from inference import/from . import/' \
		proto/inference/inference_service_pb2.py \
		proto/inference/inference_service_pb2_grpc.py \
		proto/inference/inference_service_pb2.pyi
