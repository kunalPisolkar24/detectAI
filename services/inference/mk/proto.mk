# Contract codegen. The proto in proto/ is the source of truth; the Python
# stubs beside it are derived and stay out of git.

.PHONY: proto help-proto

help-proto:
	@echo "  Codegen (mk/proto.mk):"
	@echo "    proto            generate Python gRPC stubs and type stubs into proto/"
	@echo ""

proto:
	poetry run python -m grpc_tools.protoc \
		-Iproto \
		--python_out=proto \
		--pyi_out=proto \
		--grpc_python_out=proto \
		proto/ai_service.proto
	sed -i 's/^import ai_service_pb2/from . import ai_service_pb2/' proto/ai_service_pb2_grpc.py
