import SwiftUI

struct SessionListView: View {
    @EnvironmentObject private var model: AppModel
    let project: HubProject

    var body: some View {
        List(model.sessions) { session in
            NavigationLink {
                SessionView(session: session)
            } label: {
                VStack(alignment: .leading, spacing: 4) {
                    Text(session.displayTitle)
                    Text(session.status ?? "idle")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }
        }
        .navigationTitle(project.name)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button("新会话") {
                    Task { await model.createSession() }
                }
            }
        }
        .refreshable { await model.loadSessions() }
        .overlay {
            if model.sessions.isEmpty {
                ContentUnavailableView("暂无会话", systemImage: "bubble.left.and.bubble.right", description: Text("点右上角新建，或在电脑上开始一个会话。"))
            }
        }
        .task { await model.openProject(project) }
    }
}
