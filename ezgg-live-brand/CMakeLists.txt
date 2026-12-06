# EZGG Live brand plugin. Built by scripts/brand.ps1, which supplies:
#   OBS_SOURCE_DIR   OBS Studio source at the tag in plugins.lock.json (headers only)
#   OBS_LIB_DIR      obs.lib + obs-frontend-api.lib, import libs made from the shipped DLLs
#   CMAKE_PREFIX_PATH  OBS's prebuilt Qt6 (same obs-deps release the shipped Qt DLLs come from)
cmake_minimum_required(VERSION 3.24)
project(ezgg-live-brand LANGUAGES C CXX)

set(OBS_SOURCE_DIR "" CACHE PATH "OBS Studio source tree")
set(OBS_LIB_DIR "" CACHE PATH "Folder with obs.lib and obs-frontend-api.lib")

find_package(Qt6 REQUIRED COMPONENTS Core Gui Widgets)

# libobs's headers include a generated obsconfig.h; only these two values matter to a plugin
file(WRITE "${CMAKE_BINARY_DIR}/config/obsconfig.h"
     "#pragma once\n#define OBS_RELEASE_CANDIDATE 0\n#define OBS_BETA 0\n")

add_library(ezgg-live-brand MODULE src/plugin.cpp)
set_target_properties(ezgg-live-brand PROPERTIES PREFIX "" CXX_STANDARD 17 CXX_STANDARD_REQUIRED ON)
target_include_directories(ezgg-live-brand PRIVATE
  "${OBS_SOURCE_DIR}/libobs"
  "${OBS_SOURCE_DIR}/frontend/api"
  "${CMAKE_BINARY_DIR}/config")
target_compile_definitions(ezgg-live-brand PRIVATE UNICODE _UNICODE NOMINMAX WIN32_LEAN_AND_MEAN)
if(MSVC)
  target_compile_options(ezgg-live-brand PRIVATE /W3 /utf-8 /Zc:__cplusplus /permissive-)
endif()
target_link_libraries(ezgg-live-brand PRIVATE
  Qt6::Core Qt6::Gui Qt6::Widgets
  "${OBS_LIB_DIR}/obs.lib"
  "${OBS_LIB_DIR}/obs-frontend-api.lib")
