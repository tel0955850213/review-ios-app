import AVFoundation

final class Scanner {
    let device = AVCaptureDevice.default(for: .video)
    let lastRun = UserDefaults.standard.double(forKey: "lastRun")
}
