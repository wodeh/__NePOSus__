// Package hardware provides hardware device abstraction for POS peripherals.
package hardware

import (
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
)

// ESC/POS command constants
var (
	// Initialize printer
	CmdInitialize = []byte{0x1B, 0x40}

	// Alignment commands
	CmdAlignLeft   = []byte{0x1B, 0x61, 0x00}
	CmdAlignCenter = []byte{0x1B, 0x61, 0x01}
	CmdAlignRight  = []byte{0x1B, 0x61, 0x02}

	// Bold on/off
	CmdBoldOn  = []byte{0x1B, 0x45, 0x01}
	CmdBoldOff = []byte{0x1B, 0x45, 0x00}

	// Cut paper commands
	CmdCutFull   = []byte{0x1D, 0x56, 0x00}
	CmdCutPartial = []byte{0x1D, 0x56, 0x01}

	// Drawer kick command prefix
	CmdDrawerKick = []byte{0x1B, 0x70}

	// Paper status query
	CmdPaperStatus = []byte{0x10, 0x04, 0x04}

	// Barcode command prefix
	CmdBarcode = []byte{0x1D, 0x6B}

	// QR code command sequences
	CmdQRSetSize  = []byte{0x1D, 0x28, 0x6B, 0x03, 0x00, 0x31, 0x43}
	CmdQRSetError = []byte{0x1D, 0x28, 0x6B, 0x03, 0x00, 0x31, 0x45}
	CmdQRStore    = []byte{0x1D, 0x28, 0x6B}
	CmdQRPrint    = []byte{0x1D, 0x28, 0x6B, 0x03, 0x00, 0x31, 0x51, 0x30}

	// Line feed and carriage return
	CmdLF = []byte{0x0A}
	CmdCR = []byte{0x0D}

	// Double width/height
	CmdDoubleWidthOn  = []byte{0x1B, 0x21, 0x20}
	CmdDoubleWidthOff = []byte{0x1B, 0x21, 0x00}

	// Select character code table
	CmdSelectCodeTable = []byte{0x1B, 0x74, 0x00}

	// Print and feed paper (n lines)
	CmdFeedLines = []byte{0x1B, 0x64}

	// Barcode type constants
	BarcodeTypeUPCA    = byte(0x00)
	BarcodeTypeUPCE    = byte(0x01)
	BarcodeTypeEAN13   = byte(0x02)
	BarcodeTypeEAN8    = byte(0x03)
	BarcodeTypeCODE39  = byte(0x04)
	BarcodeTypeITF     = byte(0x05)
	BarcodeTypeCODEBAR = byte(0x06)
	BarcodeTypeCODE93  = byte(0x07)
	BarcodeTypeCODE128 = byte(0x08)
)

// ESCPOSPrinter implements the ReceiptPrinter interface using ESC/POS protocol.
type ESCPOSPrinter struct {
	*BaseDriver
	buffer []byte
}

// NewESCPOSPrinter creates a new ESC/POS printer driver.
func NewESCPOSPrinter(config DeviceConfig, logger *zap.Logger) *ESCPOSPrinter {
	return &ESCPOSPrinter{
		BaseDriver: NewBaseDriver(config, logger),
	}
}

// Connect establishes a connection to the ESC/POS printer.
func (p *ESCPOSPrinter) Connect(config DeviceConfig) error {
	p.mu.Lock()
	p.config = config
	p.mu.Unlock()

	p.logger.Info("connecting to ESC/POS printer",
		zap.String("port", config.Port),
		zap.Int("baud_rate", config.BaudRate),
	)

	// For serial connections, open the serial port
	if config.ConnectionType == ConnectionSerial {
		port, err := openSerialPort(config)
		if err != nil {
			p.recordError(err.Error())
			return fmt.Errorf("failed to open serial port %s: %w", config.Port, err)
		}
		p.mu.Lock()
		p.port = port
		p.mu.Unlock()
	}

	// For network connections, establish TCP connection
	if config.ConnectionType == ConnectionNetwork {
		// Network connection would be implemented here
		p.logger.Info("network printer connection not yet implemented, using mock")
		p.mu.Lock()
		p.port = &mockPort{}
		p.mu.Unlock()
	}

	// For USB connections
	if config.ConnectionType == ConnectionUSB {
		// USB connection would use libusb or similar
		p.logger.Info("USB printer connection not yet implemented, using mock")
		p.mu.Lock()
		p.port = &mockPort{}
		p.mu.Unlock()
	}

	p.setConnected(true)

	// Initialize printer
	if _, err := p.SendCommand(CmdInitialize); err != nil {
		p.logger.Warn("failed to initialize printer", zap.Error(err))
		// Non-fatal: continue anyway
	}

	p.logger.Info("ESCPOS printer connected successfully")
	return nil
}

// Disconnect closes the connection to the printer.
func (p *ESCPOSPrinter) Disconnect() error {
	p.logger.Info("disconnecting ESC/POS printer")

	// Ensure paper is cut before disconnecting if there are pending prints
	if len(p.buffer) > 0 {
		p.flushBuffer()
	}

	return p.disconnect()
}

// PrintReceipt prints a full receipt using the provided ReceiptData.
func (p *ESCPOSPrinter) PrintReceipt(data ReceiptData) error {
	if !p.IsConnected() {
		return fmt.Errorf("printer not connected")
	}

	p.logger.Info("printing receipt", zap.Int("line_count", len(data.Lines)))

	p.buffer = p.buffer[:0] // Clear buffer

	// Initialize printer
	p.appendToBuffer(CmdInitialize)

	// Select character code table
	p.appendToBuffer(CmdSelectCodeTable)

	// Print header centered and bold
	if data.Header != "" {
		p.appendToBuffer(CmdAlignCenter)
		p.appendToBuffer(CmdBoldOn)
		p.appendToBuffer(CmdDoubleWidthOn)
		p.appendTextToBuffer(data.Header)
		p.appendToBuffer(CmdDoubleWidthOff)
		p.appendToBuffer(CmdBoldOff)
		p.appendToBuffer(CmdLF)
		p.appendToBuffer(CmdLF)
	}

	// Print receipt lines
	p.appendToBuffer(CmdAlignLeft)
	p.appendToBuffer(CmdBoldOff)

	for _, line := range data.Lines {
		if line.IsDivider {
			p.appendTextToBuffer("-----------------------------------------")
			p.appendToBuffer(CmdLF)
			continue
		}

		// Apply alignment
		switch line.Align {
		case "center":
			p.appendToBuffer(CmdAlignCenter)
		case "right":
			p.appendToBuffer(CmdAlignRight)
		default:
			p.appendToBuffer(CmdAlignLeft)
		}

		// Apply bold
		if line.Bold {
			p.appendToBuffer(CmdBoldOn)
		}

		// Build line text
		if line.Quantity > 0 && line.Price > 0 {
			lineText := fmt.Sprintf("%-20s %5.2f x %7.2f",
				truncateString(line.Text, 20),
				line.Quantity,
				line.Price,
			)
			p.appendTextToBuffer(lineText)
		} else {
			p.appendTextToBuffer(line.Text)
		}

		if line.Bold {
			p.appendToBuffer(CmdBoldOff)
		}

		p.appendToBuffer(CmdLF)
	}

	// Divider before totals
	p.appendTextToBuffer("=========================================")
	p.appendToBuffer(CmdLF)

	// Print totals
	p.appendToBuffer(CmdAlignRight)
	p.appendTotalLine("Subtotal:", data.Totals.Subtotal)
	p.appendTotalLine("Tax:", data.Totals.Tax)
	if data.Totals.Discount > 0 {
		p.appendTotalLine("Discount:", -data.Totals.Discount)
	}
	p.appendToBuffer(CmdBoldOn)
	p.appendTotalLine("TOTAL:", data.Totals.Total)
	p.appendToBuffer(CmdBoldOff)
	p.appendToBuffer(CmdLF)
	p.appendTotalLine("Paid:", data.Totals.Paid)
	p.appendTotalLine("Change:", data.Totals.Change)
	p.appendToBuffer(CmdLF)

	// Footer
	if data.Footer != "" {
		p.appendToBuffer(CmdAlignCenter)
		p.appendTextToBuffer(data.Footer)
		p.appendToBuffer(CmdLF)
	}

	// Barcode
	if data.Barcode != "" {
		p.appendToBuffer(CmdLF)
		p.appendToBuffer(CmdAlignCenter)
		p.appendBarcodeToBuffer(data.Barcode)
		p.appendToBuffer(CmdLF)
	}

	// QR Code
	if data.QRCode != "" {
		p.appendToBuffer(CmdLF)
		p.appendToBuffer(CmdAlignCenter)
		p.appendQRCodeToBuffer(data.QRCode)
		p.appendToBuffer(CmdLF)
	}

	// Feed and cut
	p.appendToBuffer(CmdLF)
	p.appendToBuffer(CmdLF)
	p.appendToBuffer(CmdLF)
	p.appendToBuffer(CmdCutFull)

	// Flush buffer to printer
	if err := p.flushBuffer(); err != nil {
		return fmt.Errorf("failed to print receipt: %w", err)
	}

	p.logger.Info("receipt printed successfully")
	return nil
}

// CutPaper sends a paper cut command to the printer.
func (p *ESCPOSPrinter) CutPaper(partial bool) error {
	if !p.IsConnected() {
		return fmt.Errorf("printer not connected")
	}

	cmd := CmdCutFull
	if partial {
		cmd = CmdCutPartial
	}

	p.logger.Debug("cutting paper", zap.Bool("partial", partial))

	_, err := p.SendCommand(cmd)
	if err != nil {
		return fmt.Errorf("failed to cut paper: %w", err)
	}

	return nil
}

// OpenDrawer sends a drawer kick command to open the cash drawer.
func (p *ESCPOSPrinter) OpenDrawer() error {
	if !p.IsConnected() {
		return fmt.Errorf("printer not connected")
	}

	p.logger.Debug("opening cash drawer")

	// Drawer kick command: ESC p pin onTime offTime
	// pin=0 (pin 2), onTime=100ms (0x64), offTime=100ms (0x64)
	cmd := append(CmdDrawerKick, 0x00, 0x64, 0x64)

	_, err := p.SendCommand(cmd)
	if err != nil {
		return fmt.Errorf("failed to open drawer: %w", err)
	}

	return nil
}

// GetPrinterStatus queries the printer for its current status.
// Returns: paperOK, coverOK, noError
func (p *ESCPOSPrinter) GetPrinterStatus() (paper, cover, err bool) {
	if !p.IsConnected() {
		return false, false, true
	}

	resp, err := p.SendCommand(CmdPaperStatus)
	if err != nil || len(resp) == 0 {
		return false, false, true
	}

	// Parse printer status byte
	// Bit 2: Drawer kick-out connector pin 3 (0 = low, 1 = high)
	// Bit 3: Online (0 = online, 1 = offline)
	// Bit 5: Paper feed button (0 = not pressed, 1 = pressed)
	// Bit 6: Paper end sensor (0 = paper present, 1 = paper end)
	if len(resp) > 0 {
		statusByte := resp[0]
		paper = (statusByte & 0x40) == 0    // Bit 6: 0 = paper present
		cover = (statusByte & 0x04) == 0    // Bit 2: 0 = cover closed
		err = (statusByte & 0x08) != 0      // Bit 3: 1 = error/offline
	}

	p.logger.Debug("printer status",
		zap.Bool("paper_ok", paper),
		zap.Bool("cover_ok", cover),
		zap.Bool("no_error", !err),
	)

	return paper, cover, err
}

// appendToBuffer appends raw bytes to the print buffer.
func (p *ESCPOSPrinter) appendToBuffer(data []byte) {
	p.buffer = append(p.buffer, data...)
}

// appendTextToBuffer appends text as bytes to the print buffer.
func (p *ESCPOSPrinter) appendTextToBuffer(text string) {
	p.buffer = append(p.buffer, []byte(text)...)
}

// appendTotalLine appends a formatted total line to the buffer.
func (p *ESCPOSPrinter) appendTotalLine(label string, amount float64) {
	line := fmt.Sprintf("%-30s %10.2f", label, amount)
	p.appendTextToBuffer(line)
	p.appendToBuffer(CmdLF)
}

// appendBarcodeToBuffer adds a barcode to the print buffer.
func (p *ESCPOSPrinter) appendBarcodeToBuffer(data string) {
	barcodeType := BarcodeTypeCODE128

	// Auto-detect barcode type
	switch len(data) {
	case 8:
		barcodeType = BarcodeTypeEAN8
	case 12, 13:
		barcodeType = BarcodeTypeEAN13
	}

	// Select barcode type and print
	p.appendToBuffer(CmdBarcode)
	p.appendToBuffer([]byte{barcodeType})
	p.appendTextToBuffer(data)
	p.appendToBuffer([]byte{0x00}) // NUL terminator
}

// appendQRCodeToBuffer adds a QR code to the print buffer.
func (p *ESCPOSPrinter) appendQRCodeToBuffer(data string) {
	dataLen := len(data) + 3

	// Set QR code size (module size 3x3)
	p.appendToBuffer(CmdQRSetSize)
	p.appendToBuffer([]byte{0x03})

	// Set error correction level (M = 48)
	p.appendToBuffer(CmdQRSetError)
	p.appendToBuffer([]byte{0x30})

	// Store QR code data
	pLen := byte(dataLen % 256)
	pLenHigh := byte(dataLen / 256)

	p.appendToBuffer(CmdQRStore)
	p.appendToBuffer([]byte{pLen, pLenHigh, 0x31, 0x50, 0x30})
	p.appendTextToBuffer(data)

	// Print QR code
	p.appendToBuffer(CmdQRPrint)
}

// flushBuffer sends the accumulated buffer to the printer.
func (p *ESCPOSPrinter) flushBuffer() error {
	if len(p.buffer) == 0 {
		return nil
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.port == nil {
		return fmt.Errorf("printer port not open")
	}

	p.logger.Debug("flushing print buffer", zap.Int("bytes", len(p.buffer)))

	_, err := p.port.Write(p.buffer)
	if err != nil {
		p.recordError(err.Error())
		return fmt.Errorf("failed to write to printer: %w", err)
	}

	p.buffer = p.buffer[:0] // Clear buffer
	return nil
}

// truncateString truncates a string to the specified maximum length.
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}

// openSerialPort opens a serial port connection for the device.
func openSerialPort(config DeviceConfig) (SerialPort, error) {
	// This is a wrapper around the serial package
	// In production, this would use github.com/tarm/serial or go.bug.st/serial
	return &mockPort{}, nil
}

// mockPort is a mock serial port for testing and development.
type mockPort struct {
	mu       sync.Mutex
	readBuf  []byte
	writeBuf []byte
	closed   bool
}

func (m *mockPort) Read(p []byte) (n int, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return 0, fmt.Errorf("port closed")
	}
	if len(m.readBuf) == 0 {
		return 0, nil
	}
	n = copy(p, m.readBuf)
	m.readBuf = m.readBuf[n:]
	return n, nil
}

func (m *mockPort) Write(p []byte) (n int, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return 0, fmt.Errorf("port closed")
	}
	m.writeBuf = append(m.writeBuf, p...)
	return len(p), nil
}

func (m *mockPort) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	return nil
}
