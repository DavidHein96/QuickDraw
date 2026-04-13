APP      := QuickDraw
BIN      := quickdraw
ICON     := icon.png
INSTALL  := $(HOME)/Applications

.PHONY: run build package install clean icon tidy

run:
	go run .

build:
	go build -o $(BIN) .

package: $(ICON)
	rm -rf $(APP).app
	go run fyne.io/tools/cmd/fyne@latest package -os darwin -icon $(ICON) -name $(APP)

install: package
	rm -rf $(INSTALL)/$(APP).app
	mv $(APP).app $(INSTALL)/
	@echo "Installed to $(INSTALL)/$(APP).app"

icon: $(ICON)

$(ICON):
	@echo "Missing $(ICON) — drop a square PNG at ./$(ICON)"
	@exit 1

tidy:
	go mod tidy

clean:
	rm -rf $(BIN) $(APP).app
