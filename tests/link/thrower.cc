#include <iostream>
#include <stdexcept>
template<class T> struct Q{ static T v; static int n(){ static int k=[]{return 3;}(); return k++; } }; template<class T> T Q<T>::v=T(5);
int other(int x){ std::cout<<Q<int>::n()<<"\n"; throw std::runtime_error("boom"); }
