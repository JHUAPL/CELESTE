#include <stdio.h>

int main(int argc, char** argv) {

	if (argc < 2) {
		puts("fail argc");
		return -1;
	}

	char* a = argv[1];
	int i = 0;

	if (argv[1][0] == 'a') {
		puts("SOLVED");
	}
}
