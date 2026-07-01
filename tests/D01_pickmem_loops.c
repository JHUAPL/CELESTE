#include <stdio.h>

// solve: ./D01_pickmem_loops pAssw0rDABCDEFG

int main(int argc, char** argv) {
	if (argc < 2) {
		puts("fail argc");
		return -1;
	}
	char* a = argv[1];

	int i = a[0];
	char vals[8] = {0x41, 0x42, 0x43, 0x44, 0x45, 0x46, 0x47, 0x48};
	char mem[30] = {i};

	// Input gets to choose the arrangement of its input
	for (int j = 0; j < i; j++) { 
		if (a[j] < 0x40 || a[j] > 0x52) {
			break;
		} 
		mem[a[j]-0x40] = a[j+1] % 0x7f;
	}

	if (a[1] == vals[0] && a[2] == mem[3] && a[4] == 'w' && a[3] != 0x21) {
		puts("SOLVED");
	}

}




