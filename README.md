# asset-registry-system

I made a small asset registry in Go. You can register things you own, like a laptop, a car, or a piece of land, see them all, search by name, owner, or type, change them, and delete them. You can also transfer an asset to a new owner, and every transfer is written down in the history, so you can always see who owned it and when.

The assets are saved in a file, so they are still there when you restart it. There is no database to set up and no password in the code.

To run it, you need Go, then type go run . in your terminal. The server runs on port 9020, and you can see the assets at localhost:9020/assets. It starts with three assets already in it, so you can try it right away.

I wrote tests for it too, and they all pass. You can run them with go test ./...
