#include <stdio.h>

#define MEM_SIZE 16
// angr on 4GB laptop:
// 16 char: 16s to solve
// 16 char (ARC): 14s to solve
// 24 char: 26s to solve
// 32 char: 48s to solve
// 36 char: 1m15s to solve
// 40 char: 1m35s to solve
// 44 char: 2min fail oom
// 48 char: 2min fail oom
// 48 char (ARC): 1min 42 second
// 64 char (ARC): uh, froze the system...

int main(int argc, char** argv) {

	if (argc < 2) {
		puts("fail argc");
		return -1;
	}

	char* a = argv[1];
	int i = a[0];
	char mem[MEM_SIZE] = {0};

	// memcpy 
	for (int z = 0; z < a[0] && z < MEM_SIZE; z++) { 
		mem[z] = a[z+1] % 0x7f;
	} 

	// strlen and strcmp
	char* desired = "PASSWORD";
	int j = 0;
	for (j = 0; j < a[0] && j < MEM_SIZE; j++) {  
		if (mem[j] == 0) {
			puts("fail mem");
			return -1;
		}
		if (mem[j] != desired[j % 8]) {
			puts("fail password");
			return -1;
		}
	}

	if (j != MEM_SIZE) { // 1: j == mem size
		puts("fail len");
		return -1;
	}
	puts("SOLVED");
}
