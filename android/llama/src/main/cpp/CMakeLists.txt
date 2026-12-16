# llama.cpp for on-device AI on Android: native/llama/styli_llama.cpp (shared with the iPhone app) behind a JNI wrapper
# (llama_jni.c), called from LocalLlamaEngine.kt. Pinned to the release the iPhone app's llama.xcframework comes from
# (apple/Styli/project.yml).
#   llama.cpp b13358    MIT (ggml and mtmd included, MIT)
cmake_minimum_required(VERSION 3.22.1)
project(styli_llama C CXX)

include(FetchContent)
set(CMAKE_POSITION_INDEPENDENT_CODE ON)
set(BUILD_SHARED_LIBS OFF CACHE BOOL "" FORCE)        # llama, ggml and mtmd go inside libstyli_llama.so
set(LLAMA_BUILD_COMMON OFF CACHE BOOL "" FORCE)
set(LLAMA_BUILD_TESTS OFF CACHE BOOL "" FORCE)
set(LLAMA_BUILD_TOOLS OFF CACHE BOOL "" FORCE)
set(LLAMA_BUILD_EXAMPLES OFF CACHE BOOL "" FORCE)
set(LLAMA_BUILD_SERVER OFF CACHE BOOL "" FORCE)
set(LLAMA_BUILD_APP OFF CACHE BOOL "" FORCE)
set(LLAMA_BUILD_UI OFF CACHE BOOL "" FORCE)
set(LLAMA_BUILD_HTML OFF CACHE BOOL "" FORCE)
set(LLAMA_CONNECT OFF CACHE BOOL "" FORCE)
set(LLAMA_BUILD_MTMD ON CACHE BOOL "" FORCE)          # the vision part, for reading handwriting
set(GGML_NATIVE OFF CACHE BOOL "" FORCE)              # for any arm64 device, not only the one that built it
set(GGML_OPENMP OFF CACHE BOOL "" FORCE)
FetchContent_Declare(llama GIT_REPOSITORY https://github.com/ggml-org/llama.cpp.git
  GIT_TAG 08c00f2becc85024ef5cb4d705e402bf9a65b0a0) # b13358
FetchContent_MakeAvailable(llama)

set(STYLI_NATIVE ${CMAKE_CURRENT_SOURCE_DIR}/../../../../../native/llama)
add_library(styli_llama SHARED llama_jni.c ${STYLI_NATIVE}/styli_llama.cpp)
target_include_directories(styli_llama PRIVATE ${STYLI_NATIVE}/include ${llama_SOURCE_DIR}/tools/mtmd)
target_link_libraries(styli_llama PRIVATE llama mtmd log)
target_link_options(styli_llama PRIVATE "-Wl,-z,max-page-size=16384") # 16 KB pages, as Android 15 devices can have
