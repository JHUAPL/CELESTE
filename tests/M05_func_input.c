#include <stdio.h>

int func1(int input) {
	if (input == 100) {
		return 1;
	} else if (input == 0x1337) {
		return 1;
	} else if (input == 0x70534) {
		return 1;
	}
	return 0;
}

int main(int argc, char** argv) {
	if (argc < 2) {
		puts("fail argc");
		return -1;
	}
	char* a = argv[1];
	if (!(func1(a[7]))) {
		return -1;
	}
	puts("SOLVED");
}

