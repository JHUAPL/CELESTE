#include <stdio.h>
#include <stdlib.h>

int main(int argc, char** argv) {

	if (argc < 2) {
		puts("fail argv");
	}
	
	char* u = argv[1];
	char buf[4096];

	int idx;
	if (u[0] < 0 || u[2] < 0) {
		puts("fail negative");
		return -1;
	}
	idx = u[0]  * u[2];

	if (idx > 4096) {
		puts("fail oob");
			return -1;
	}

	buf[idx] = u[1];

	if (buf[3840] == 'C') {
		puts("SOLVED");
	} 
	return -1;
}
