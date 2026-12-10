import SwiftUI

struct AccountView: View {
    var body: some View {
        Button("Delete Account", role: .destructive) { deleteAccount() }
    }
    func deleteAccount() {}
}
