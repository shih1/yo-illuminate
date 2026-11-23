import Cocoa
import WebKit

private let daemonAddr = ProcessInfo.processInfo.environment["ILLUMINATE_ADDR"] ?? "127.0.0.1:17171"
private let baseURL = URL(string: "http://\(daemonAddr)")!
private let healthURL = URL(string: "http://\(daemonAddr)/api/health")!

private func isDaemonHealthy() -> Bool {
    guard let data = try? Data(contentsOf: healthURL) else { return false }
    return !data.isEmpty
}

private func findDaemonBinary() -> String? {
    let fm = FileManager.default
    let exeDir = URL(fileURLWithPath: CommandLine.arguments[0]).standardizedFileURL.deletingLastPathComponent()
    let candidates = [
        fm.currentDirectoryPath + "/backend/bin/illuminate",
        exeDir.deletingLastPathComponent().appendingPathComponent("backend/bin/illuminate").path,
        exeDir.appendingPathComponent("illuminate").path,
    ]
    return candidates.first { fm.isExecutableFile(atPath: $0) }
}

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
    private var window: NSWindow!
    private var webView: WKWebView!
    private var daemonProcess: Process?
    private var daemonStdin: Pipe?

    func applicationDidFinishLaunching(_ notification: Notification) {
        startDaemonIfNeeded()
        setupMenu()
        setupWindow()
        webView.load(URLRequest(url: baseURL))
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
        true
    }

    func applicationWillTerminate(_ notification: Notification) {
        try? daemonStdin?.fileHandleForWriting.close()
        if let proc = daemonProcess, proc.isRunning {
            proc.terminate()
        }
    }

    private func startDaemonIfNeeded() {
        if isDaemonHealthy() { return }
        guard let bin = findDaemonBinary() else {
            fputs("illuminate-hud: backend/bin/illuminate not found. Build it with: go -C backend build -o bin/illuminate ./cmd/illuminate\n", stderr)
            return
        }
        let proc = Process()
        proc.executableURL = URL(fileURLWithPath: bin)
        proc.arguments = ["serve", "--addr", daemonAddr, "--watch-stdin"]
        let pipe = Pipe()
        proc.standardInput = pipe
        do {
            try proc.run()
            daemonProcess = proc
            daemonStdin = pipe
        } catch {
            fputs("illuminate-hud: failed to start daemon: \(error)\n", stderr)
            return
        }
        let deadline = Date().addingTimeInterval(4.0)
        while Date() < deadline {
            if isDaemonHealthy() { return }
            Thread.sleep(forTimeInterval: 0.05)
        }
    }

    private func setupWindow() {
        let rect = NSRect(x: 0, y: 0, width: 840, height: 460)
        let style: NSWindow.StyleMask = [.titled, .closable, .miniaturizable, .resizable]
        window = NSWindow(contentRect: rect, styleMask: style, backing: .buffered, defer: false)
        window.title = "Illuminate"
        window.minSize = NSSize(width: 640, height: 320)
        window.center()

        let cfg = WKWebViewConfiguration()
        webView = WKWebView(frame: rect, configuration: cfg)
        webView.autoresizingMask = [.width, .height]
        window.contentView = webView
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
    }

    private func setupMenu() {
        let mainMenu = NSMenu()
        let appItem = NSMenuItem()
        mainMenu.addItem(appItem)
        let appMenu = NSMenu()
        appMenu.addItem(NSMenuItem(title: "Reload", action: #selector(reloadPage), keyEquivalent: "r"))
        appMenu.addItem(NSMenuItem.separator())
        appMenu.addItem(NSMenuItem(title: "Quit Illuminate", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q"))
        appItem.submenu = appMenu

        let editItem = NSMenuItem()
        mainMenu.addItem(editItem)
        let editMenu = NSMenu(title: "Edit")
        editMenu.addItem(NSMenuItem(title: "Copy", action: #selector(NSText.copy(_:)), keyEquivalent: "c"))
        editMenu.addItem(NSMenuItem(title: "Paste", action: #selector(NSText.paste(_:)), keyEquivalent: "v"))
        editMenu.addItem(NSMenuItem(title: "Select All", action: #selector(NSText.selectAll(_:)), keyEquivalent: "a"))
        editItem.submenu = editMenu
        NSApp.mainMenu = mainMenu
    }

    @objc private func reloadPage() {
        webView.reload()
    }
}

MainActor.assumeIsolated {
    let app = NSApplication.shared
    app.setActivationPolicy(.regular)
    let delegate = AppDelegate()
    app.delegate = delegate
    app.run()
}
