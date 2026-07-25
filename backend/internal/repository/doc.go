// Package repository 实现数据访问层。
//
// 三层分层约定：
//   - controller: HTTP 入口，参数解析与响应封装
//   - service:    业务逻辑
//   - repository: 数据访问（本包）
//
// 依赖方向：controller → service → repository
//
// 当前为脚手架阶段，待首个数据访问用例出现时在此包内添加实现。
package repository
