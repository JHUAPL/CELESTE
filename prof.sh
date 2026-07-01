if [[ $1 == "mem" ]]; then
	echo "Mem profiling..."
	go tool pprof -http=0.0.0.0:8081 -no_browser ./celeste.mem
else
	echo "CPU profiling..."
	go tool pprof -http=0.0.0.0:8081 -no_browser ./cpu.pprof
fi
