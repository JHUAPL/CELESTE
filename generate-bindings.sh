set -euxo pipefail

if [[ -d "bindings" ]]; then 
	rm -r bindings
fi
mkdir bindings
cd bindings
gopy build -name="pycel" ../api/
