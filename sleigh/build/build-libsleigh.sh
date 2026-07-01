#set -euxo pipefail
cmake --build build --parallel 8
rm libsleigh.a
rm -r static-lib-tmp
mkdir static-lib-tmp
for f in `cat static-lib-files`; do
	cp $f static-lib-tmp
	cd static-lib-tmp
	base=$(echo $f | rev | cut -d "/" -f-1 | rev)
	ar x $base
	rm $base
	cd ..
done
shopt -s nullglob
cp ./build/_deps/ghidrasource-src/Ghidra/Features/Decompiler/src/decompile/zlib/*.o static-lib-tmp
cd static-lib-tmp
ar rcs libsleigh.a *
cp libsleigh.a ..
