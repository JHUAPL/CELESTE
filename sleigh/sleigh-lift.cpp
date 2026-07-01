#include "sleigh-lift.h"
#include "sleigh-lift.hpp"
#include <iostream>

void cFreeEnd(void* scon){
    freeEnd(scon);
}

const char* cDisassembleAt(void* scon, unsigned int addr){
    return disassembleAt(scon, addr);
}

void* cInit(char* sla_file_name, char* pspec_file_name) {
    return init(sla_file_name, pspec_file_name);
}

void cLoadBytes(void* scon, char* bytes, unsigned int bytes_size, unsigned int addr){
    return loadBytes(scon, bytes, bytes_size, addr);
}
