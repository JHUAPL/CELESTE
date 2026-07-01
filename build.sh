set -euo pipefail

# make sure libsleigh is around
if ! [[ -f "/usr/lib/libsleigh.a" ]]; then
	echo "Copying libsleigh.a to /usr/lib..."
	sudo cp ./libsleigh.a /usr/lib/

	echo "Installing zlib..."
	sudo apt install libz-dev
fi

if ! [[ -f "/usr/local/lib/libyices.a" ]]; then 
	echo "Didn't find libyices.a, building yices..."
	sudo apt install libgmp-dev gperf build-essential pkg-config autoconf make
	if ! [[ -d "yices2" ]]; then
		git clone https://github.com/SRI-CSL/yices2
	fi
	cd yices2 && autoconf
	# we do in fact need thread safety
	./configure --enable-thread-safety
	make
	sudo make install
	cd ..
fi

if ! which go; then 
	echo "Installing go..."
	wget https://go.dev/dl/go1.26.1.linux-amd64.tar.gz
	sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go1.26.1.linux-amd64.tar.gz
	echo "export PATH=$PATH:/usr/local/go/bin" >> ~/.bashrc
	source ~/.bashrc
fi

cd cmd
GODEBUG=x509negativeserial=1 CGO_ENABLED=1 CC=gcc go build -o cel -tags "cgo netgo osusergo static_build" -ldflags "-w -s -linkmode=external '-extldflags=-static -lm -lpthread'" .
cp ./cel ..
cd ..
chmod +x cel
