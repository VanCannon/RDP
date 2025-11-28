package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins for demo
	},
	Subprotocols: []string{"guacamole"},
}

func main() {
	http.HandleFunc("/api/ws", handleWebSocket)
	log.Println("Server starting on :8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func handleWebSocket(w http.ResponseWriter, r *http.Request) {
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("Upgrade error:", err)
		return
	}
	defer ws.Close()

	guacdAddr := fmt.Sprintf("%s:%s", os.Getenv("GUACD_HOSTNAME"), os.Getenv("GUACD_PORT"))
	if os.Getenv("GUACD_HOSTNAME") == "" {
		guacdAddr = "localhost:4822"
	}

	guacd, err := net.Dial("tcp", guacdAddr)
	if err != nil {
		log.Println("Failed to connect to guacd:", err)
		return
	}
	defer guacd.Close()

	// Create a buffered reader for guacd to avoid losing data during handshake/proxy transition
	guacdReader := bufio.NewReader(guacd)

	// 1. Handshake with guacd
	// We need to select the protocol (rdp)
	// The handshake involves sending a "select" instruction

	// Parse query parameters
	query := r.URL.Query()
	width := query.Get("width")
	height := query.Get("height")
	dpi := query.Get("dpi")

	// Default values if missing
	if width == "" {
		width = "1024"
	}
	if height == "" {
		height = "768"
	}
	if dpi == "" {
		dpi = "96"
	}

	// For this demo, we'll hardcode some connection parameters.
	// In a real app, these would come from the client or a database.
	config := map[string]string{
		"hostname":               "192.168.10.184", // REPLACE WITH TARGET IP
		"port":                   "3389",
		"ignore-cert":            "true",
		"security":               "any",
		"username":               "Administrator",
		"password":               "Mp4mKt!8",
		"disable-bitmap-caching": "true",
		"enable-wallpaper":       "true",
		"enable-theming":         "true",
		"enable-menu-animations": "true",
		"color-depth":            "32",
		"width":                  width,
		"height":                 height,
		"dpi":                    dpi,
		"resize-method":          "display-update",
	}

	// Send "select" instruction
	err = sendGuacamoleInstruction(guacd, "select", "rdp")
	if err != nil {
		log.Println("Error sending select:", err)
		return
	}

	// Read "args" instruction from guacd
	instruction, args, err := readGuacamoleInstruction(guacdReader)
	if err != nil || instruction != "args" {
		log.Println("Expected args, got:", instruction, err)
		return
	}

	// Construct "size" instruction (client screen size)
	// Hardcoded for now, should come from client handshake
	err = sendGuacamoleInstruction(guacd, "size", "1024", "768", "96")
	if err != nil {
		log.Println("Error sending size:", err)
		return
	}

	// Construct "audio" and "video" instructions (supported formats)
	err = sendGuacamoleInstruction(guacd, "audio", "audio/L16", "rate=44100", "channels=2")
	if err != nil {
		log.Println("Error sending audio:", err)
		return
	}
	err = sendGuacamoleInstruction(guacd, "video", "image/jpeg", "image/png", "image/webp")
	if err != nil {
		log.Println("Error sending video:", err)
		return
	}

	// Construct "image" instruction (supported image formats)
	err = sendGuacamoleInstruction(guacd, "image", "image/png", "image/jpeg")
	if err != nil {
		log.Println("Error sending image:", err)
		return
	}

	// Respond to "args" with "connect"
	// We need to match the order of args provided by guacd
	connectArgs := make([]string, len(args))
	for i, argName := range args {
		if val, ok := config[argName]; ok {
			connectArgs[i] = val
		} else {
			connectArgs[i] = ""
		}
		logVal := connectArgs[i]
		if argName == "password" {
			logVal = "***"
		}
		log.Printf("Connection Param: %s = %s", argName, logVal)
	}

	err = sendGuacamoleInstruction(guacd, "connect", connectArgs...)
	if err != nil {
		log.Println("Error sending connect:", err)
		return
	}

	// Wait for "ready" instruction
	instruction, args, err = readGuacamoleInstruction(guacdReader)
	if err != nil || instruction != "ready" {
		log.Println("Expected ready, got:", instruction, err)
		return
	}

	log.Println("Guacamole connection established!")

	// Send "ready" to client
	err = sendGuacamoleInstruction(wsWrapper{ws}, "ready", args...)
	if err != nil {
		log.Println("Error sending ready to client:", err)
		return
	}

	// Send "size" to client to ensure display is sized correctly
	// layer 0, width 1024, height 768
	err = sendGuacamoleInstruction(wsWrapper{ws}, "size", "0", "1024", "768")
	if err != nil {
		log.Println("Error sending size to client:", err)
		return
	}

	// Proxy loop
	var wg sync.WaitGroup
	wg.Add(2)

	// guacd -> websocket
	go func() {
		defer wg.Done()
		buf := make([]byte, 4096)
		for {
			n, err := guacdReader.Read(buf)
			if err != nil {
				if err != io.EOF {
					log.Println("guacd read error:", err)
				}
				return
			}
			log.Printf("guacd -> ws: %s", string(buf[:n]))
			// Write raw bytes to websocket
			// Use BinaryMessage to avoid UTF-8 validation issues if we split a character
			err = ws.WriteMessage(websocket.BinaryMessage, buf[:n])
			if err != nil {
				log.Println("ws write error:", err)
				return
			}
		}
	}()

	// websocket -> guacd
	go func() {
		defer wg.Done()

		// Create a ticker to send keep-alives to guacd
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()

		// Goroutine to handle keep-alives
		go func() {
			for range ticker.C {
				// Send nop to guacd to keep connection alive
				// This is important because if the client is idle, guacd might time out
				err := sendGuacamoleInstruction(guacd, "nop")
				if err != nil {
					log.Println("Error sending keep-alive to guacd:", err)
					return
				}
			}
		}()

		for {
			_, message, err := ws.ReadMessage()
			if err != nil {
				if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
					log.Printf("ws read error: %v", err)
				}
				// Close guacd connection immediately to unblock the other goroutine
				guacd.Close()
				return
			}

			// Parse and filter instructions
			// The client might send internal instructions (empty opcode) which guacd doesn't understand.
			// We need to filter them out.
			reader := bufio.NewReader(bytes.NewReader(message))
			for {
				opcode, args, err := readGuacamoleInstruction(reader)
				if err != nil {
					if err != io.EOF {
						// It's common to hit EOF if the message ended cleanly between instructions
						// But readGuacamoleInstruction returns error if it hits EOF in the middle of an instruction
						// If it hits EOF at the very beginning, it returns EOF.
						if err.Error() != "EOF" {
							log.Println("Error parsing instruction from ws:", err)
						}
					}
					break
				}

				// Ignore internal "empty" opcode (used for keep-alive/internal)
				if opcode == "" {
					// Respond to keep-alive
					err = sendGuacamoleInstruction(wsWrapper{ws}, "nop")
					if err != nil {
						log.Println("ws write error (keep-alive):", err)
						guacd.Close()
						return
					}

					// We are already sending keep-alives via ticker, so we don't strictly need to forward this one,
					// but forwarding it doesn't hurt.
					// However, to be safe and avoid double-sending if the ticker is active, let's just rely on the ticker
					// OR just forward this one.
					// Let's stick to the ticker approach for reliability and just respond to client here.
					continue
				}

				log.Printf("ws -> guacd: %s", opcode)
				err = sendGuacamoleInstruction(guacd, opcode, args...)
				if err != nil {
					log.Println("guacd write error:", err)
					guacd.Close()
					return
				}
			}
		}
	}()

	wg.Wait()
}

// Wrapper to make websocket conn satisfy io.Writer for sendGuacamoleInstruction
type wsWrapper struct {
	*websocket.Conn
}

func (w wsWrapper) Write(p []byte) (int, error) {
	err := w.Conn.WriteMessage(websocket.TextMessage, p)
	if err != nil {
		return 0, err
	}
	return len(p), nil
}

// Helper to write a Guacamole instruction
func sendGuacamoleInstruction(w io.Writer, opcode string, args ...string) error {
	var sb strings.Builder

	// Opcode
	sb.WriteString(fmt.Sprintf("%d.%s", len(opcode), opcode))

	// Args
	for _, arg := range args {
		sb.WriteString(fmt.Sprintf(",%d.%s", len(arg), arg))
	}

	sb.WriteString(";")

	_, err := w.Write([]byte(sb.String()))
	return err
}

// Helper to read a Guacamole instruction
func readGuacamoleInstruction(reader *bufio.Reader) (string, []string, error) {
	var elements []string
	var currentElement strings.Builder
	var length int

	for {
		// Read length
		lenStr, err := reader.ReadString('.')
		if err != nil {
			return "", nil, err
		}
		lenStr = strings.TrimSuffix(lenStr, ".")

		fmt.Sscanf(lenStr, "%d", &length)

		// Read content
		content := make([]byte, length)
		_, err = io.ReadFull(reader, content)
		if err != nil {
			return "", nil, err
		}
		currentElement.Write(content)
		elements = append(elements, currentElement.String())
		currentElement.Reset()

		// Check delimiter
		delim, err := reader.ReadByte()
		if err != nil {
			return "", nil, err
		}

		if delim == ';' {
			break
		} else if delim != ',' {
			return "", nil, fmt.Errorf("unexpected delimiter: %c", delim)
		}
	}

	if len(elements) == 0 {
		return "", nil, fmt.Errorf("empty instruction")
	}

	return elements[0], elements[1:], nil
}
