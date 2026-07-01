#include <stdio.h>

int main(int argc, char** argv) {

	char vals[8];
	vals[0] = '0';
	vals[1] = 'b';
	vals[2] = 'W';
	vals[3] = 'd';
	vals[4] = 'e';
	vals[5] = 'a';
	vals[6] = 'Z';
	vals[7] = 'f';

	if (argc < 2) {
		puts("fail argc");
		return -1;
	}

	char* a = argv[1];

	if (a[0] < 0 || a[10] < 0 || a[2] < 0) {
		puts("fail negative indices");
		return -1;
	}
	if (a[0] < 6 && a[10] < 8 && a[2] < 8) {
		if ((vals[a[0]] + vals[a[10]]) * vals[a[2]] == 17848) {
			puts("SOLVED");
		}
	} 
}
