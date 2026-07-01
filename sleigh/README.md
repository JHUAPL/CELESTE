# sleigh

We rely on Ghidra's SLEIGH decompiler. We build through the https://github.com/lifting-bits/sleigh Trail of Bits repository (Apache-2.0 licensed) since it also builds the spec files for us.

If you want to build a fresh libsleigh.a:

Clone https://github.com/lifting-bits/sleigh and check out 4b7000b597c575c26de4184f3183e580c21171c3.

Then copy the following files in build back ino the tree, and run the `build-libsleigh.sh` file:
static-lib-files
build-libsleigh.sh
extra-tools/sleigh-lift/src/main.cpp
extra-tools/sleigh-lift/CMakeLists.txt

Then, copy the libsleigh.a file to your system libraries (for example, maybe /usr/lib/x86_64-linux-gnu/).
