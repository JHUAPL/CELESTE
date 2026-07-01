#include <stdio.h>

int main(int argc, char** argv) {

	if (argc < 2) {
		puts("fail argc");
		return -1;
	}

	int i = 0;
	char* a = argv[1];
	//char mem[100] = {0};
	char mem[100];
	for (i = 0; i < 80; i++) {
		if (i >= 10) {
			if (a[i] == 0) {
				break;
			}
			if (a[i] > 'e' && a[i] < 'k') {
				mem[i] = 1;
			}
		}
	}

	int valid = 1;
	for (int x = 10; x < i; x++) {
		if (mem[x] == 0) {
			valid = 0;
			break;
		}
	}
	if (valid == 1) {
		puts("SOLVED");
	} 
}
