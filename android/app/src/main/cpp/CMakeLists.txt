# whisper.cpp for Audire on Android: transcribes a recording on the device that made it, called through JNI
# (whisper_jni.c). Pinned to the release the desktop app ships (core/desktop/audio/CMakeLists.txt).
#   whisper.cpp 1.9.6    MIT (ggml included, MIT)
cmake_minimum_required(VERSION 3.22.1)
project(styli_whisper C CXX)

include(FetchContent)
set(CMAKE_POSITION_INDEPENDENT_CODE ON)               # static whisper and ggml go into a shared library
set(BUILD_SHARED_LIBS OFF CACHE BOOL "" FORCE)        # whisper and ggml go inside libstyli_whisper.so
set(WHISPER_BUILD_EXAMPLES OFF CACHE BOOL "" FORCE)
set(WHISPER_BUILD_TESTS OFF CACHE BOOL "" FORCE)
set(WHISPER_BUILD_SERVER OFF CACHE BOOL "" FORCE)
set(GGML_NATIVE OFF CACHE BOOL "" FORCE)              # for any arm64 device, not only the one that built it
set(GGML_OPENMP OFF CACHE BOOL "" FORCE)              # ggml's own threads
FetchContent_Declare(whisper GIT_REPOSITORY https://github.com/ggml-org/whisper.cpp.git
  GIT_TAG 96ec4d9823e9d0211944172da35f9f29134af990) # v1.9.6
FetchContent_MakeAvailable(whisper)

add_library(styli_whisper SHARED whisper_jni.c)
target_link_libraries(styli_whisper PRIVATE whisper log)
target_link_options(styli_whisper PRIVATE "-Wl,-z,max-page-size=16384") # 16 KB pages, as Android 15 devices can have
