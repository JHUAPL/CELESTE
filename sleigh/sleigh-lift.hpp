void freeEnd(void* scon);
const char* disassembleAt(void* scon, int addr);
void* init(char* sla_file_name, char* pspec_file_name);
void loadBytes(void* scon, char* bytes, unsigned int bytes_size, unsigned int addr);
