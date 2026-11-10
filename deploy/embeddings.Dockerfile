# Every query starts with the same instruction, which is about half of the text the
# model reads. llama-server can remember such a start, but not for embeddings. This
# builds the one library that decides it, from the version used below. The build
# stops if the line to change is not there.
FROM ubuntu:26.04 AS server
RUN apt-get update && apt-get install -y build-essential cmake git libssl-dev
WORKDIR /src
RUN git init -q && git fetch -q --depth 1 https://github.com/ggml-org/llama.cpp 525dba5653262812d0a607e9ef1d81a9c74a2fee && git checkout -q FETCH_HEAD
RUN sed -i 's/return type == SERVER_TASK_TYPE_EMBEDDING || type == /return type == /' tools/server/server-task.h && ! git diff --quiet
RUN cmake -B build -DCMAKE_BUILD_TYPE=Release -DGGML_NATIVE=OFF -DGGML_BACKEND_DL=ON -DGGML_CPU=OFF -DLLAMA_BUILD_TESTS=OFF && \
  cmake --build build -j "$(nproc)" --target llama-server

# The model is part of the image, so a new pod does not depend on Hugging Face.
FROM ghcr.io/ggml-org/llama.cpp:server-b13719@sha256:39d531ef01cf30b251ab62fcab590bd8476e8a47f03f371ac6b0830859759365
# Security updates since that image was made. Pebble is a tool that is not used here.
RUN apt-get update && apt-get upgrade -y && rm -rf /var/lib/apt/lists/* /usr/bin/pebble
COPY --from=server /src/build/bin/libllama-server-impl.so /app/
ADD --chmod=444 --checksum=sha256:06507c7b42688469c4e7298b0a1e16deff06caf291cf0a5b278c308249c3e439 \
  https://huggingface.co/Qwen/Qwen3-Embedding-0.6B-GGUF/resolve/370f27d7550e0def9b39c1f16d3fbaa13aa67728/Qwen3-Embedding-0.6B-Q8_0.gguf \
  /model.gguf
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app/llama-server", "--model", "/model.gguf", "--embedding", "--pooling", "last", "--host", "0.0.0.0", "--port", "8080"]
# Room for one search query at a time. Queries have at most 2,000 bytes.
CMD ["--ctx-size", "2048", "--batch-size", "2048", "--ubatch-size", "2048", "--parallel", "1"]
