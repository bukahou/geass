#!/usr/bin/env python3
"""
AV 信息抓取脚本
从 JavDB 获取 AV 作品的详细信息并更新到数据库

使用方法:
    pip install requests beautifulsoup4 mysql-connector-python
    python fetch_av_info.py

环境变量:
    GEASS_DB_USERNAME - 数据库用户名
    GEASS_DB_PASSWORD - 数据库密码
"""

import os
import re
import time
import random
import mysql.connector
from typing import Optional, Dict, Any
from dataclasses import dataclass
from datetime import datetime

try:
    import requests
    from bs4 import BeautifulSoup
except ImportError:
    print("请先安装依赖: pip install requests beautifulsoup4 mysql-connector-python")
    exit(1)


@dataclass
class AVInfo:
    """AV 作品信息"""
    code: str
    title: Optional[str] = None
    director: Optional[str] = None
    maker: Optional[str] = None
    label: Optional[str] = None
    series: Optional[str] = None
    release_date: Optional[str] = None
    duration: Optional[int] = None  # 分钟


class AVFetcher:
    """AV 信息抓取器"""

    def __init__(self):
        self.session = requests.Session()
        self.session.headers.update({
            'User-Agent': 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36',
            'Accept-Language': 'ja-JP,ja;q=0.9,en-US;q=0.8,en;q=0.7',
            'Accept': 'text/html,application/xhtml+xml,application/xml;q=0.9,image/webp,*/*;q=0.8',
        })

    def fetch_from_javdb(self, code: str) -> Optional[AVInfo]:
        """从 JavDB 获取信息"""
        try:
            # 搜索页面
            search_url = f"https://javdb.com/search?q={code}&f=all"
            resp = self.session.get(search_url, timeout=15)

            if resp.status_code != 200:
                print(f"  [JavDB] 搜索失败: HTTP {resp.status_code}")
                return None

            soup = BeautifulSoup(resp.text, 'html.parser')

            # 找到匹配的结果
            items = soup.select('.movie-list .item')
            detail_url = None

            for item in items:
                item_code = item.select_one('.video-title strong')
                if item_code and code.upper() in item_code.text.upper():
                    link = item.select_one('a')
                    if link and link.get('href'):
                        detail_url = 'https://javdb.com' + link['href']
                        break

            if not detail_url:
                print(f"  [JavDB] 未找到匹配结果")
                return None

            # 获取详情页
            time.sleep(random.uniform(1, 2))
            resp = self.session.get(detail_url, timeout=15)

            if resp.status_code != 200:
                return None

            soup = BeautifulSoup(resp.text, 'html.parser')
            info = AVInfo(code=code)

            # 解析标题
            title_elem = soup.select_one('.video-title')
            if title_elem:
                # 移除番号部分，只保留标题
                title_text = title_elem.get_text(strip=True)
                info.title = re.sub(r'^[A-Z]+-\d+\s*', '', title_text)

            # 解析详情面板
            panels = soup.select('.movie-panel-info .panel-block')
            for panel in panels:
                label = panel.select_one('strong')
                if not label:
                    continue
                label_text = label.get_text(strip=True)
                value_elem = panel.select_one('.value, a')

                if '日期' in label_text or '發行' in label_text:
                    if value_elem:
                        date_text = value_elem.get_text(strip=True)
                        # 转换日期格式
                        try:
                            info.release_date = datetime.strptime(date_text, '%Y-%m-%d').strftime('%Y-%m-%d')
                        except:
                            pass

                elif '時長' in label_text or '長度' in label_text:
                    if value_elem:
                        duration_text = value_elem.get_text(strip=True)
                        match = re.search(r'(\d+)', duration_text)
                        if match:
                            info.duration = int(match.group(1))

                elif '導演' in label_text or '監督' in label_text:
                    if value_elem:
                        info.director = value_elem.get_text(strip=True)

                elif '片商' in label_text or 'メーカー' in label_text:
                    if value_elem:
                        info.maker = value_elem.get_text(strip=True)

                elif '發行' in label_text or 'レーベル' in label_text:
                    if value_elem:
                        info.label = value_elem.get_text(strip=True)

                elif '系列' in label_text:
                    if value_elem:
                        info.series = value_elem.get_text(strip=True)

            return info

        except Exception as e:
            print(f"  [JavDB] 错误: {e}")
            return None

    def fetch_from_javlibrary(self, code: str) -> Optional[AVInfo]:
        """从 JAVLibrary 获取信息 (备用)"""
        try:
            search_url = f"https://www.javlibrary.com/ja/vl_searchbyid.php?keyword={code}"
            resp = self.session.get(search_url, timeout=15)

            if resp.status_code != 200:
                return None

            soup = BeautifulSoup(resp.text, 'html.parser')
            info = AVInfo(code=code)

            # 解析标题
            title_elem = soup.select_one('#video_title a')
            if title_elem:
                info.title = title_elem.get_text(strip=True)

            # 解析其他信息
            # 发行日期
            date_elem = soup.select_one('#video_date .text')
            if date_elem:
                info.release_date = date_elem.get_text(strip=True)

            # 时长
            length_elem = soup.select_one('#video_length .text')
            if length_elem:
                match = re.search(r'(\d+)', length_elem.get_text())
                if match:
                    info.duration = int(match.group(1))

            # 导演
            director_elem = soup.select_one('#video_director .text a')
            if director_elem:
                info.director = director_elem.get_text(strip=True)

            # 片商
            maker_elem = soup.select_one('#video_maker .text a')
            if maker_elem:
                info.maker = maker_elem.get_text(strip=True)

            # 厂牌
            label_elem = soup.select_one('#video_label .text a')
            if label_elem:
                info.label = label_elem.get_text(strip=True)

            return info

        except Exception as e:
            print(f"  [JAVLibrary] 错误: {e}")
            return None

    def fetch(self, code: str) -> Optional[AVInfo]:
        """从多个源获取信息"""
        # 先尝试 JavDB
        info = self.fetch_from_javdb(code)
        if info and info.title:
            return info

        # 备用: JAVLibrary
        time.sleep(random.uniform(1, 2))
        info = self.fetch_from_javlibrary(code)
        if info and info.title:
            return info

        return None


class Database:
    """数据库操作"""

    def __init__(self):
        self.conn = mysql.connector.connect(
            host=os.environ.get('GEASS_DB_HOST', 'localhost'),
            port=3306,
            user=os.environ.get('GEASS_DB_USERNAME', ''),
            password=os.environ.get('GEASS_DB_PASSWORD', ''),
            database='geass_v2',
            charset='utf8mb4'
        )
        self.cursor = self.conn.cursor(dictionary=True)

    def get_pending_codes(self) -> list:
        """获取需要补全的番号列表"""
        self.cursor.execute("""
            SELECT id, code, actress
            FROM av
            WHERE title IS NULL
            ORDER BY id
        """)
        return self.cursor.fetchall()

    def update_av_info(self, code: str, info: AVInfo) -> bool:
        """更新 AV 信息"""
        try:
            updates = []
            params = []

            if info.title:
                updates.append("title = %s")
                params.append(info.title)
            if info.director:
                updates.append("director = %s")
                params.append(info.director)
            if info.maker:
                updates.append("maker = %s")
                params.append(info.maker)
            if info.label:
                updates.append("label = %s")
                params.append(info.label)
            if info.series:
                updates.append("series = %s")
                params.append(info.series)
            if info.release_date:
                updates.append("release_date = %s")
                params.append(info.release_date)
            if info.duration:
                updates.append("duration = %s")
                params.append(info.duration)

            if not updates:
                return False

            params.append(code)
            sql = f"UPDATE av SET {', '.join(updates)} WHERE code = %s"
            self.cursor.execute(sql, params)
            self.conn.commit()
            return True

        except Exception as e:
            print(f"  [DB] 更新失败: {e}")
            self.conn.rollback()
            return False

    def close(self):
        self.cursor.close()
        self.conn.close()


def main():
    print("=" * 60)
    print("AV 信息抓取脚本")
    print("=" * 60)

    # 检查环境变量
    if not os.environ.get('GEASS_DB_PASSWORD'):
        print("\n警告: 未设置 GEASS_DB_PASSWORD 环境变量")
        print("请运行: export GEASS_DB_PASSWORD='your_password'")
        return

    # 初始化
    db = Database()
    fetcher = AVFetcher()

    # 获取待处理列表
    pending = db.get_pending_codes()
    total = len(pending)

    print(f"\n待处理: {total} 条记录\n")

    if total == 0:
        print("没有需要补全的记录")
        db.close()
        return

    # 统计
    success = 0
    failed = 0

    for i, row in enumerate(pending, 1):
        code = row['code']
        actress = row['actress']

        print(f"[{i}/{total}] {code} ({actress})")

        # 抓取信息
        info = fetcher.fetch(code)

        if info and info.title:
            # 更新数据库
            if db.update_av_info(code, info):
                success += 1
                print(f"  ✓ {info.title[:40]}...")
                if info.release_date:
                    print(f"    日期: {info.release_date}")
                if info.duration:
                    print(f"    时长: {info.duration}分钟")
            else:
                failed += 1
                print(f"  ✗ 数据库更新失败")
        else:
            failed += 1
            print(f"  ✗ 未找到信息")

        # 避免请求过快
        if i < total:
            delay = random.uniform(2, 4)
            print(f"  等待 {delay:.1f}s...")
            time.sleep(delay)

    # 汇总
    print("\n" + "=" * 60)
    print(f"完成! 成功: {success}, 失败: {failed}")
    print("=" * 60)

    db.close()


if __name__ == '__main__':
    main()
