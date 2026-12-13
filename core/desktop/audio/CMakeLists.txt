# The programs the desktop app records and transcribes with, shipped beside it so nothing has to be installed
# (docs/audire-and-nexus-paths-plan.md, "The desktop app"). The Go core stays free of cgo and runs them as programs.
#
#   styli-audio   records the microphone or the computer's sound (miniaudio), and writes and reads Ogg Opus (libopus, libogg)
#   whisper-cli   whisper.cpp's own transcriber
#
# Every library is pinned to a release commit and has a permissive licence (no copyleft):
#   miniaudio 0.11.26    public domain or MIT No Attribution
#   libogg 1.3.6         BSD 3-clause
#   libopus 1.6.1        BSD 3-clause, with royalty-free patent licences
#   whisper.cpp 1.9.6    MIT (ggml included, MIT)
# Their licence texts are copied to the output as THIRD-PARTY-NOTICES.txt, which ships with the app.
#
# Build: cmake -S core/desktop/audio -B out/audio-build -DCMAKE_BUILD_TYPE=Release && cmake --build out/audio-build -j
# (make desktop-audio does this). It downloads the sources from GitHub the first time.
cmake_minimum_required(VERSION 3.28)
project(styli_audio C CXX)

option(STYLI_WHISPER "build whisper-cli too" ON)

include(FetchContent)
set(BUILD_SHARED_LIBS OFF CACHE BOOL "" FORCE)

# miniaudio is one header: fetched, not built.
FetchContent_Declare(miniaudio GIT_REPOSITORY https://github.com/mackron/miniaudio.git
  GIT_TAG 877ea4a7c2601c7b0f2a44e83dfac42e6470fea6 SOURCE_SUBDIR none) # 0.11.26

set(INSTALL_DOCS OFF CACHE BOOL "" FORCE)
set(INSTALL_PKG_CONFIG_MODULE OFF CACHE BOOL "" FORCE)
set(INSTALL_CMAKE_PACKAGE_MODULE OFF CACHE BOOL "" FORCE)
set(BUILD_TESTING OFF CACHE BOOL "" FORCE)
FetchContent_Declare(ogg GIT_REPOSITORY https://github.com/xiph/ogg.git
  GIT_TAG be05b13e98b048f0b5a0f5fa8ce514d56db5f822) # v1.3.6

set(OPUS_BUILD_PROGRAMS OFF CACHE BOOL "" FORCE)
set(OPUS_BUILD_TESTING OFF CACHE BOOL "" FORCE)
set(OPUS_INSTALL_PKG_CONFIG_MODULE OFF CACHE BOOL "" FORCE)
set(OPUS_INSTALL_CMAKE_CONFIG_MODULE OFF CACHE BOOL "" FORCE)
FetchContent_Declare(opus GIT_REPOSITORY https://github.com/xiph/opus.git
  GIT_TAG 22244de5a79bd1d6d623c32e72bf1954b56235be) # v1.6.1

FetchContent_MakeAvailable(miniaudio ogg opus)

add_executable(styli-audio styli-audio.c)
target_include_directories(styli-audio PRIVATE ${miniaudio_SOURCE_DIR})
target_link_libraries(styli-audio PRIVATE ogg opus)
if(UNIX AND NOT APPLE)
  target_link_libraries(styli-audio PRIVATE m pthread dl) # miniaudio opens PulseAudio and ALSA itself when it runs
endif()
if(APPLE)
  target_link_libraries(styli-audio PRIVATE "-framework CoreFoundation" "-framework CoreAudio" "-framework AudioToolbox")
endif()

set(notices ${miniaudio_SOURCE_DIR}/LICENSE ${ogg_SOURCE_DIR}/COPYING ${opus_SOURCE_DIR}/COPYING)
set(names "miniaudio" "libogg" "libopus")

if(STYLI_WHISPER)
  set(WHISPER_BUILD_TESTS OFF CACHE BOOL "" FORCE)
  set(WHISPER_BUILD_SERVER OFF CACHE BOOL "" FORCE)
  set(WHISPER_BUILD_EXAMPLES ON CACHE BOOL "" FORCE)
  set(WHISPER_SDL2 OFF CACHE BOOL "" FORCE)
  set(WHISPER_CURL OFF CACHE BOOL "" FORCE)
  set(WHISPER_COMMON_FFMPEG OFF CACHE BOOL "" FORCE)
  set(GGML_NATIVE OFF CACHE BOOL "" FORCE) # runs on any computer of its kind, not only the one that built it
  set(GGML_OPENMP OFF CACHE BOOL "" FORCE) # ggml's own threads, so the program needs no OpenMP library installed
  FetchContent_Declare(whisper GIT_REPOSITORY https://github.com/ggml-org/whisper.cpp.git
    GIT_TAG 96ec4d9823e9d0211944172da35f9f29134af990 EXCLUDE_FROM_ALL) # v1.9.6
  FetchContent_MakeAvailable(whisper)
  add_custom_target(whisper-program ALL DEPENDS whisper-cli) # only whisper-cli, not whisper.cpp's other examples
  set_target_properties(whisper-cli PROPERTIES RUNTIME_OUTPUT_DIRECTORY ${CMAKE_BINARY_DIR})
  list(APPEND notices ${whisper_SOURCE_DIR}/LICENSE)
  list(APPEND names "whisper.cpp and ggml")
endif()

set_target_properties(styli-audio PROPERTIES RUNTIME_OUTPUT_DIRECTORY ${CMAKE_BINARY_DIR})

# THIRD-PARTY-NOTICES.txt: each library's licence, as its licence asks of a program that ships it.
set(out ${CMAKE_BINARY_DIR}/THIRD-PARTY-NOTICES.txt)
file(WRITE ${out} "Styli's desktop app records and transcribes with these libraries.\n")
foreach(f n IN ZIP_LISTS notices names)
  file(READ ${f} text)
  file(APPEND ${out} "\n==== ${n} ====\n\n${text}")
endforeach()
