"""Serving names and the shutdown grace, single-sourced."""

from grpc_reflection.v1alpha import reflection

from proto.inference import inference_service_pb2 as pb

SERVICE_NAME = pb.DESCRIPTOR.services_by_name["InferenceService"].full_name
REFLECTION_METHOD = f"/{reflection.SERVICE_NAME}/ServerReflectionInfo"

# How long the server waits for the documents in flight when it stops.
SHUTDOWN_GRACE_SECONDS = 120
