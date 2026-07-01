/*
  Copyright (c) 2021-present, Trail of Bits, Inc.
  All rights reserved.

  This source code is licensed in accordance with the terms specified in
  the LICENSE file found in the root directory of this source tree.
*/

#include <sleigh/libsleigh.hh>

#include <cassert>
#include <iostream>
#include <string>

#define PAGE_SIZE 0x1000

static void PrintVersion(void) {
  std::cout << "sleigh-lift " << sleigh::GetGhidraVersion() << '\n';

  // Print out the commit info for the underlying GHIDRA checkout
  std::cout << "GHIDRA Version: " << sleigh::GetGhidraVersion() << '\n'
            << "GHIDRA Commit Hash: " << sleigh::GetGhidraCommitHash() << '\n'
            << "GHIDRA Release Type: " << sleigh::GetGhidraReleaseType()
            << '\n';

  // Now print out the Git commit information
  if (sleigh::HasVersionData()) {
    std::cout << "Commit Hash: " << sleigh::GetCommitHash() << '\n'
              << "Commit Date: " << sleigh::GetCommitDate() << '\n'
              << "Last commit by: " << sleigh::GetAuthorName() << " ["
              << sleigh::GetAuthorEmail() << "]\n"
              << "Commit Subject: [" << sleigh::GetCommitSubject() << "]\n"
              << '\n';
    if (sleigh::HasUncommittedChanges()) {
      std::cout << "Uncommitted changes were present during build.\n";
    } else {
      std::cout << "All changes were committed prior to building.\n";
    }
  } else {
    std::cout << "No extended version information found!\n";
  }
}

struct page {
	uint64_t start;
	uint64_t end;
	char* data;
};

class InMemoryLoadImage : public ghidra::LoadImage {
public:
    explicit InMemoryLoadImage()
        : LoadImage("nofile") {}

    void AddBuffer(char* buf, uint64_t size, uint64_t offset) {
        // End == last usable address (off by one)
        struct page np = { offset, offset+size-1, (char*)malloc(size+0x100) };
        //printf("Adding page: offset 0x%x end 0x%x\n", offset, offset+size);
        if (np.data == NULL) {
          printf("sleigh-go error: failed to allocate memory of size 0x%lx\n", size);
        } else {
          ps.push_back(np);
          memcpy(np.data, buf, size);
        }
    }

    void loadFill(unsigned char *ptr, int size,
                const ghidra::Address &addr) override {
        uint64_t start = addr.getOffset();

        //printf("reading from start 0x%x of size 0x%x\n", start, size);

        // Possible multi-page read with minimal conditionals
        int read = 0;
        while (read <= size) {
    	      page curr = {0, 0, NULL};
    	      int limit = size-read;

    	      //printf("1 limit is 0x%x and read is 0x%x and sizei s 0x%x\n", limit, read, size);
    	      for (page & p : ps) {
        	      if (p.start <= start && p.end >= start) {
        	          curr = p;
        	          if (p.end < start + limit) {
        	            //printf("end is less than start+limit end 0x%x start 0x%x limit 0x%x\n", p.end, start, limit);
            	      	limit = p.end-start;
        	          }
        	          break;
      	        }
    	      }
    	      //printf("2 limit is 0x%x and read is 0x%x and sizei s 0x%x\n", limit, read, size);

    	      if (curr.data == NULL) {
        	      //printf("sleigh-go error: page not found for addr 0x%lx\n", start);
        	      // If not found, fill with null bytes
        	      for (int i = 0; i < limit; i++) {
      	          //printf("byte 0x%x of read\n", read+i);
        	          ptr[read+i] = '\x00';
                }
        	      return;
    	      }

    	      for (int i = 0; i < limit; i++) {
    	          //printf("byte 0x%x of read is 0x%x\n", read+i, curr.data[(start-curr.start)+i] & 0xff);
    	          ptr[read+i] = curr.data[(start-curr.start)+i];
            }

            // Go to next byte
            limit += 1;
            read += limit;
            start += limit;
        }
    }
    
    std::string getArchType(void) const override { return "memory"; }
    void adjustVma(long) override {}

private:
    std::string image_buffer;
    std::vector<page> ps;
};


struct sleighContainer {
    char* scratchString;
    int stringSize;
    int stringSeek;
    ghidra::Sleigh* enginePtr;
    InMemoryLoadImage* memLoadImage;
    ghidra::ContextInternal* ctx;
};


void addToString(sleighContainer* sc, const char* new_input) {
  //printf("Add to string! adding to existing string : %s\n", new_input);
  //printf("...with a current seek %d and size %d\n", sc->stringSeek, sc->stringSize);
  int str_size = strlen(new_input);
  if (str_size+sc->stringSeek >= sc->stringSize) {
    int new_size = str_size + sc->stringSeek;
    // Add buffer to reduce # of reallocs
    new_size += 0x100;
    printf("realloc from size %d-->%d\n", sc->stringSize, new_size);
    sc->scratchString = (char*)realloc(sc->scratchString, new_size);
    if (sc->scratchString == NULL) {
      printf("sleigh-go: failed to realloc string\n");
    }
    sc->stringSize = new_size;
  }
  memcpy(sc->scratchString+sc->stringSeek, new_input, str_size);
  // Ensure null termination
  sc->stringSeek += str_size;
  sc->scratchString[sc->stringSeek] = '\x00';
  //printf("resultatnt string: %s\n", sc->scratchString);
}


class AssemblyPrinter : public ghidra::AssemblyEmit {
public:
  AssemblyPrinter(sleighContainer* s) {
    sc = s;
  }
  void dump(const ghidra::Address &addr, const std::string &mnemonic,
            const std::string &body) override {
    //printf("start of assembly dump\n\n\n\n\n");
    std::stringstream ss;
    //addr.printRaw(std:cout);
    addr.printRaw(ss);
    ss << + ": " + mnemonic + " " + body + "\n";
    addToString(sc, ss.str().c_str());
    //printf("dest is now: %s\n", sc->scratchString);
    //std::cout << ": " << mnemonic << ' ' << body << std::endl;
  }
private:
  sleighContainer* sc;
};

static void PrintVarData(std::ostream &s, ghidra::VarnodeData &data) {
  s << '(' << data.space->getName() << ',';
  data.space->printOffset(s, data.offset);
  s << ',' << std::dec << data.size << ')';
}

class PcodePrinter : public ghidra::PcodeEmit {
public:
  PcodePrinter(sleighContainer* s) {
    sc = s;
  }
  void dump(const ghidra::Address &, ghidra::OpCode op,
            ghidra::VarnodeData *outvar, ghidra::VarnodeData *vars,
            int32_t isize) override {
    // if (outvar) {
    //   PrintVarData(std::cout, *outvar);
    //   std::cout << " = ";
    // }
    // std::cout << get_opname(op);
    // for (int32_t i = 0; i < isize; ++i) {
    //   std::cout << ' ';
    //   PrintVarData(std::cout, vars[i]);
    // }
    // std::cout << std::endl;
    //printf("entering print pcode dump\n\n");
    std::stringstream ss;
    if (outvar) {
      ss << '(' << outvar->space->getName() << ',';
      outvar->space->printOffset(ss, outvar->offset);
      ss << ',' << std::dec << outvar->size << ')';
      ss << " = ";
    }
    ss << get_opname(op);
    for (int32_t i = 0; i < isize; ++i) {
      ss << ' ';
      PrintVarData(ss, vars[i]);
    }
    ss << "\n";
    addToString(sc, ss.str().c_str());
  }
private:
  sleighContainer* sc;
};

static void PrintAssembly(sleighContainer* scon, uint64_t addr, size_t len) {
  AssemblyPrinter asm_emit(scon);
  //PcodePrinter pcode_emit(scon->scratchString);
  ghidra::Address cur_addr(scon->enginePtr->getDefaultCodeSpace(), addr),
      last_addr(scon->enginePtr->getDefaultCodeSpace(), addr + len);
  while (cur_addr < last_addr) {
    //printf("entering print assembly, enginePtr is %p\n\n", scon->enginePtr);
    int32_t instr_len = scon->enginePtr->printAssembly(asm_emit, cur_addr);
    std::stringstream ss;
    ss << "instr_len: " + std::to_string(instr_len) + "\n";
    addToString(scon, ss.str().c_str());
    //printf("requesting the one operation for 0x%x curr addr\n", cur_addr);
    //scon->enginePtr->oneInstruction(pcode_emit, cur_addr);

    // Cannot combine this to += because C++ is atrocious
    cur_addr = cur_addr + instr_len;
  }
}

static void PrintPcode(sleighContainer* scon, uint64_t addr, size_t len) {
  PcodePrinter pcode_emit(scon);
  ghidra::Address cur_addr(scon->enginePtr->getDefaultCodeSpace(), addr),
      last_addr(scon->enginePtr->getDefaultCodeSpace(), addr + len);
  while (cur_addr < last_addr) {
    int32_t instr_len = scon->enginePtr->oneInstruction(pcode_emit, cur_addr);
    cur_addr = cur_addr + instr_len;
  }
}
  
struct LiftArgs {
  const std::string action, sla_file_name, bytes;
  const std::optional<uint64_t> addr;
  const std::optional<std::string> root_sla_dir, pspec_file_name;
};


void* init(char* sla_file, char* pspec_file) {
  setbuf(stdout, NULL);
  setbuf(stderr, NULL);

  sleighContainer* scon = (sleighContainer*) malloc(sizeof(sleighContainer));
  try {
    // Init Sleigh components
    ghidra::AttributeId::initialize();
    ghidra::ElementId::initialize();
    scon->ctx = new ghidra::ContextInternal();
    scon->memLoadImage = new InMemoryLoadImage();
    scon->enginePtr = new ghidra::Sleigh(scon->memLoadImage, scon->ctx);
    // Starter string size
    scon->scratchString = (char*)malloc(0x1000);
    scon->stringSize = 0x1000;
    scon->stringSeek = 0;

    // Parse SLA
    ghidra::DocumentStorage storage;
    std::istringstream sla("<sleigh>" + std::string(sla_file) + "</sleigh>");
    ghidra::Element *root =
        storage.parseDocument(sla)->getRoot();
    storage.registerTag(root);

    ghidra::Element *pspec_root =
        storage.openDocument(std::string(pspec_file))->getRoot();
    storage.registerTag(pspec_root);

    scon->enginePtr->initialize(storage);
    scon->enginePtr->allowContextSet(false);

    // Now that context symbol names are loaded by the translator
    // we can set the default context
    // This imitates what is done in
    //   void Architecture::parseProcessorConfig(DocumentStorage &store)
    const ghidra::Element *el = storage.getTag("processor_spec");  
    if (el) {
      ghidra::XmlDecode decoder(scon->enginePtr, el);
      ghidra::uint4 elemId = decoder.openElement(ghidra::ELEM_PROCESSOR_SPEC);
      for (;;) {
        ghidra::uint4 subId = decoder.peekElement();
        if (subId == 0)
          break;
        else if (subId == ghidra::ELEM_CONTEXT_DATA) {
          scon->ctx->decodeFromSpec(decoder);
          break;
        } else {
          decoder.openElement();
          decoder.closeElementSkipping(subId);
        }
      }
      decoder.closeElement(elemId);
    }
    
  } catch (ghidra::LowlevelError err) {
    std::cout << "GHIDRA LOWLEVEL ERROR: " << "\n";
    std::cout << "error: " << err.explain << "\n" << std::flush;
    scon = NULL;
  } catch (ghidra::DecoderError err) {
    std::cout << "GHIDRA DECODER ERROR: " << "\n";
    std::cout << "error: " << err.explain << "\n" << std::flush;
    scon = NULL;
  }
 
  return scon;
}

void loadBytes(void* scon, char* bytes, uint bytes_size, uint offset) {
  sleighContainer* sc = (sleighContainer*) scon;
  sc->memLoadImage->AddBuffer(bytes, bytes_size, offset);
}

const char* disassembleAt(void* scon, int addr){
  //printf("disassembln: %p and 0x%x\n", scon, addr);
  sleighContainer* sc = (sleighContainer*) scon;
  //delete sc->scratchString;
  //sc->scratchString = new std::string();
  sc->scratchString[0] = '\x00';
  sc->stringSeek = 0;
  try {
    PrintAssembly(sc, addr, 1);
    PrintPcode(sc, addr, 1);
  } catch (ghidra::LowlevelError err) {
    std::cout << "GHIDRA LOWLEVEL ERROR: " << "\n";
    std::cout << "error: " << err.explain << "\n" << std::flush;
  } catch (ghidra::DecoderError err) {
    std::cout << "GHIDRA DECODER ERROR: " << "\n";
    std::cout << "error: " << err.explain << "\n" << std::flush;
  }
  //sc->scratchString[0] = '\x00';
  //printf("value at scon scratch string is %s\n", sc->scratchString);
  return sc->scratchString;
}

void freeEnd(void* scon){
  sleighContainer* sc = (sleighContainer*) scon;
  //delete sc->scratchString;
  
  // Got some leaks but that's ok!

  //delete load_image;
  //delete ctx;
  //delete global_string_ptr;
}
