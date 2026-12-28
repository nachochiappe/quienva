import AppKit

let folder = URL(fileURLWithPath: CommandLine.arguments[1])
for size in [16, 32, 128, 256, 512] {
    for scale in [1, 2] {
        let pixels = size * scale
        let bitmap = NSBitmapImageRep(
            bitmapDataPlanes: nil, pixelsWide: pixels, pixelsHigh: pixels,
            bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
            colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0
        )!
        NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: bitmap)
        let factor = CGFloat(pixels) / 100
        NSGraphicsContext.current!.cgContext.scaleBy(x: factor, y: factor)

        NSColor(srgbRed: 0.11, green: 0.33, blue: 0.89, alpha: 1).setFill()
        NSBezierPath(roundedRect: NSRect(x: 8, y: 8, width: 84, height: 84), xRadius: 19, yRadius: 19).fill()
        NSColor.white.setFill()
        let bell = NSBezierPath()
        bell.move(to: NSPoint(x: 31, y: 34))
        bell.curve(to: NSPoint(x: 50, y: 72), controlPoint1: NSPoint(x: 33, y: 44), controlPoint2: NSPoint(x: 28, y: 72))
        bell.curve(to: NSPoint(x: 69, y: 34), controlPoint1: NSPoint(x: 72, y: 72), controlPoint2: NSPoint(x: 67, y: 44))
        bell.close()
        bell.fill()
        NSBezierPath(roundedRect: NSRect(x: 26, y: 33, width: 48, height: 7), xRadius: 3.5, yRadius: 3.5).fill()
        NSBezierPath(ovalIn: NSRect(x: 46, y: 68, width: 8, height: 8)).fill()
        NSBezierPath(roundedRect: NSRect(x: 43, y: 23, width: 14, height: 6), xRadius: 3, yRadius: 3).fill()
        NSGraphicsContext.current = nil
        let suffix = scale == 2 ? "@2x" : ""
        let file = folder.appendingPathComponent("icon_\(size)x\(size)\(suffix).png")
        try bitmap.representation(using: .png, properties: [:])!.write(to: file)
    }
}
