import SwiftUI

struct ProjectListView: View {
    @EnvironmentObject private var model: AppModel

    var body: some View {
        NavigationStack {
            List {
                if model.offline {
                    Text("电脑离线。请确认电脑上的 Danmo Work 已打开，并且 Hub 已连接。")
                        .foregroundStyle(.orange)
                }
                if !model.error.isEmpty, !model.offline {
                    Text(model.error).foregroundStyle(.red)
                }
                ForEach(model.projects) { project in
                    NavigationLink {
                        SessionListView(project: project)
                    } label: {
                        VStack(alignment: .leading, spacing: 4) {
                            Text(project.name).font(.headline)
                            if let directory = project.directory, !directory.isEmpty {
                                Text(directory).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                            }
                        }
                    }
                }
            }
            .navigationTitle("项目")
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("解除配对") { model.unpair() }
                }
            }
            .refreshable { await model.loadProjects() }
            .overlay {
                if model.loading && model.projects.isEmpty {
                    ProgressView()
                } else if model.projects.isEmpty && !model.loading {
                    ContentUnavailableView("暂无项目", systemImage: "folder", description: Text("在电脑上的 Danmo Work 里创建项目后，这里会同步出现。"))
                }
            }
            .task { await model.loadProjects() }
        }
    }
}
