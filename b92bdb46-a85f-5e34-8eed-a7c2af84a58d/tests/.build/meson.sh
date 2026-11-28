#!/bin/sh
# Verifier image copy.
# meson 1.11.2, installed from the hash-locked meson.lock beside this file, started as a module so
# the build files it writes call it back the same way.
exec /usr/bin/python3 -m mesonbuild.mesonmain "$@"
