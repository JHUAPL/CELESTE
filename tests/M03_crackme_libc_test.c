#include <stdlib.h>
#include <stdio.h>
#include <string.h>

int main(int argc, char** argv) {
	if (argc < 2) {
		exit(-1);
	}
	if (strcmp(argv[1], "my_p@ssw0rd") == 0) {
		puts("SOLVED");
	}

}
