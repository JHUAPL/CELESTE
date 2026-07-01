#include <stdio.h>

// Solve: ./M09_udw_pickmem_password 90886132

int main(int argc, char** argv) {
        if (argc < 2) {
                puts("fail argc");
                return -1;
        }
        char* a = argv[1];

        // nine possible letters
        char vals[10] = {0x41, 0x4f, 0x44, 0x52, 0x45, 0x46, 0x57, 0x48, 0x53, 0x50};
        char mem[100] = {0};

        // choose the indexes of these values
        for (int j = 0; j < 10; j++) {
                if (a[j] > 0x39 || a[j] < 0x30) {
                        // must be ascii 0-9
                        continue;
                }
                mem[j] = vals[a[j]-0x30];
        }

        //printf("Mem: %s\n", mem);
        // Symbolic memory indices 
        if (mem[0] == 'P' && mem[1] == 'A' && mem[2] == 'S' && mem[3] == 'S' & 
mem[4] == 'W' && mem[5] == 'O' && mem[6] == 'R' && mem[7] == 'D' && mem[8] == 'P' && mem[9] == 'A') {
                puts("SOLVED");
        }

}

