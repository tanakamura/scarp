// C++ over two objects: exceptions through both, templates that both have (COMDAT), a static object.
#include <iostream>
#include <map>
#include <string>
#include <stdexcept>
#include <vector>
struct S{ ~S(){ std::cout<<"~S\n"; } }; static S gs;
template<class T> struct Q{ static T v; static int n(){ static int k=[]{return 3;}(); return k++; } }; template<class T> T Q<T>::v=T(5);
int other(int);
int main(){ std::map<std::string,int> m{{"a",1},{"b",2}}; for(auto&p:m) std::cout<<p.first<<p.second<<"\n";
 try{ S s; other(3); }catch(const std::runtime_error&e){ std::cout<<"caught "<<e.what()<<"\n"; }
 try{ std::vector<int> v; (void)v.at(3); }catch(std::exception&e){ std::cout<<e.what()<<"\n"; }
 std::cout<<Q<int>::v<<Q<int>::n()<<Q<int>::n()<<std::endl; }
