#include <stdlib.h>
#include <stdio.h>

int bark() {
	printf("bark!\n");
	return 1;
}

int meow() {
	printf("meow!\n");
	return 1;
}

typedef int animal_sound();

int main(int argc, char** argv) {

	if (argc < 2) {
		puts("argc");
		return -1;
	}

	char* u = argv[1];

	animal_sound *funcs[2] = {bark, meow};

	// Make ascii 1 into decimal 1
	u[0] -= '0';

	if (u[0] >= 2 || u[0] < 0) {
		puts("fail");
		return -1;
	}

	funcs[u[0]]();

	return -1;
}
