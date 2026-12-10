import AVFoundation
import AuthenticationServices

final class CameraModel {
    let device = AVCaptureDevice.default(for: .video)
    let defaults = UserDefaults.standard
    let provider = ASAuthorizationAppleIDProvider()
}
