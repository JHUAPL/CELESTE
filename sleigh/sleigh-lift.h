#ifdef __cplusplus
extern "C" {
#endif
    void cFreeEnd();
    void* cInit(char* sla_file_name, char* pspec_file_name);
    const char* cDisassembleAt(void* scon, unsigned int addr);
    void cLoadBytes(void* scon, char* bytes, unsigned int bytes_size, unsigned int addr);    
#ifdef __cplusplus
}
#endif
