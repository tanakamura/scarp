// A regex, a thread, a file system call and an exception carried between threads.
#include <regex>
#include <iostream>
#include <thread>
#include <future>
#include <filesystem>
#include <sstream>
#include <locale>
int main(){ std::regex r("(\\w+)@(\\w+)"); std::string s="a@b cc@dd"; for(std::sregex_iterator i(s.begin(),s.end(),r),e;i!=e;++i) std::cout<<(*i)[2]<<"\n";
 auto f=std::async(std::launch::async,[]{ thread_local int k=5; return ++k; }); std::cout<<f.get()<<"\n"; std::cout<<std::filesystem::exists("/")<<"\n";
 std::ostringstream o; o.imbue(std::locale::classic()); o<<3.25<<std::hex<<255; std::cout<<o.str()<<"\n"; try{ std::rethrow_exception(std::async([]{throw 5;return 1;}).get()?nullptr:nullptr);}catch(int x){std::cout<<x<<"\n";} }
