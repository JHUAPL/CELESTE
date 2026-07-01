# Building

You need the following dependencies:

## yices2

We use yices to SMT solve. Install it like this:

```
apt install libgmp-dev gperf
git clone https://github.com/SRI-CSL/yices2
cd yices2 && autoconf
# we do in fact need thread safety
./configure --enable-thread-safety
make
sudo make install
# for python bindings
sudo ln -sf /usr/local/lib/libyices.so.2.6 /usr/lib/ 
```

## go

If you don't have go installed already:

```
wget https://go.dev/dl/go1.22.3.linux-amd64.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go1.22.3.linux-amd64.tar.gz
echo "export PATH=$PATH:/usr/local/go/bin" >> ~/.bashrc
```

## Ghidra/SLA

We use the SLA files from Ghidra to disassemble bytes. We include sla.zip and libsleigh.a in this repo just for ease of use, so you don't have to get them yourself.

If you want to build a new `libsleigh.a`, please read `sleigh/README.md`.
